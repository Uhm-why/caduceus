package pki

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"time"
)

// GenerateCA generates a self-signed Ed25519 root Certificate Authority (CA)
// valid for 10 years, returning the PEM-encoded certificate and private key.
func GenerateCA() (*KeyPair, error) {
	caPubKey, caPrivKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}

	marshPrivKey, err := x509.MarshalPKCS8PrivateKey(caPrivKey)
	if err != nil {
		return nil, err
	}

	keyPEM := pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: marshPrivKey,
	}

	encodedKeyPEM := pem.EncodeToMemory(&keyPEM)

	serial, err := generateSerialNumber()
	if err != nil {
		return nil, err
	}

	caTemplate := x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "caduceus-ca",
			Organization: []string{"Caduceus"},
		},
		NotBefore:             time.Now().Add(-1 * time.Minute),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}

	caDER, err := x509.CreateCertificate(rand.Reader, &caTemplate, &caTemplate, caPubKey, caPrivKey)
	if err != nil {
		return nil, err
	}

	caPEM := pem.Block{
		Type:  "CERTIFICATE",
		Bytes: caDER,
	}

	encodedCAPEM := pem.EncodeToMemory(&caPEM)

	return &KeyPair{
		CertPEM: encodedCAPEM,
		KeyPEM:  encodedKeyPEM,
	}, nil
}
