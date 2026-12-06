package pki

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"time"
)

// GenerateLeafCert creates a subordinate Ed25519 leaf certificate signed by the
// provided root CA KeyPair, with ClientAuth and ServerAuth extended key usages for mTLS.
func GenerateLeafCert(caKeyPair *KeyPair, opts CertificateOptions) (*KeyPair, error) {
	caCertBlock, _ := pem.Decode(caKeyPair.CertPEM)
	if caCertBlock == nil {
		return nil, errors.New("empty Cert PEM block supplied")
	}
	if caCertBlock.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("expected block type `CERTIFICATE`, got %s", caCertBlock.Type)
	}

	caCert, err := x509.ParseCertificate(caCertBlock.Bytes)
	if err != nil {
		return nil, err
	}

	caKeyBlock, _ := pem.Decode(caKeyPair.KeyPEM)
	if caKeyBlock == nil {
		return nil, errors.New("empty Key PEM block supplied")
	}
	if caKeyBlock.Type != "PRIVATE KEY" {
		return nil, fmt.Errorf("expected block type `PRIVATE KEY`, got %s", caKeyBlock.Type)
	}

	caPrivKey, err := x509.ParsePKCS8PrivateKey(caKeyBlock.Bytes)
	if err != nil {
		return nil, err
	}

	leafPubKey, leafPrivKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}

	marshLeafKey, err := x509.MarshalPKCS8PrivateKey(leafPrivKey)
	if err != nil {
		return nil, err
	}

	leafKeyPEM := pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: marshLeafKey,
	}

	encodedLeafKeyPEM := pem.EncodeToMemory(&leafKeyPEM)

	leafSerial, err := generateSerialNumber()
	if err != nil {
		return nil, err
	}

	validity := opts.Validity
	if validity <= 0 {
		validity = 365 * 24 * time.Hour
	}

	now := time.Now()

	leafTemplate := x509.Certificate{
		SerialNumber:          leafSerial,
		Subject:               pkix.Name{CommonName: opts.CommonName, Organization: []string{"Caduceus"}},
		NotBefore:             now.Add(-1 * time.Minute),
		NotAfter:              now.Add(validity),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		IsCA:                  false,
		BasicConstraintsValid: true,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
		DNSNames:              opts.SANs,
		IPAddresses:           opts.IPs,
	}

	leafDER, err := x509.CreateCertificate(rand.Reader, &leafTemplate, caCert, leafPubKey, caPrivKey)
	if err != nil {
		return nil, err
	}

	leafCertPEM := pem.Block{
		Type:  "CERTIFICATE",
		Bytes: leafDER,
	}

	encodedLeafCertPEM := pem.EncodeToMemory(&leafCertPEM)

	return &KeyPair{
		CertPEM: encodedLeafCertPEM,
		KeyPEM:  encodedLeafKeyPEM,
	}, nil
}
