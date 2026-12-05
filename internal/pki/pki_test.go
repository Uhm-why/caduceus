package pki

import (
	"crypto/x509"
	"encoding/pem"
	"net"
	"testing"
	"time"
)

func TestGenerateCA(t *testing.T) {
	caPair, err := GenerateCA()
	if err != nil {
		t.Fatalf("GenerateCA failed: %v", err)
	}

	if len(caPair.CertPEM) == 0 || len(caPair.KeyPEM) == 0 {
		t.Fatal("GenerateCA returned empty certificate or key PEM")
	}

	certBlock, _ := pem.Decode(caPair.CertPEM)
	if certBlock == nil || certBlock.Type != "CERTIFICATE" {
		t.Fatalf("invalid CA certificate PEM block: %v", certBlock)
	}

	caCert, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		t.Fatalf("failed to parse CA certificate DER: %v", err)
	}

	if !caCert.IsCA {
		t.Error("expected CA certificate to have IsCA = true")
	}
	if !caCert.BasicConstraintsValid {
		t.Error("expected BasicConstraintsValid = true on CA certificate")
	}
	if caCert.Subject.CommonName != "caduceus-ca" {
		t.Errorf("expected CommonName 'caduceus-ca', got %q", caCert.Subject.CommonName)
	}
	expectedUsage := x509.KeyUsageCertSign | x509.KeyUsageCRLSign
	if caCert.KeyUsage&expectedUsage != expectedUsage {
		t.Errorf("expected KeyUsage %v, got %v", expectedUsage, caCert.KeyUsage)
	}

	keyBlock, _ := pem.Decode(caPair.KeyPEM)
	if keyBlock == nil || keyBlock.Type != "PRIVATE KEY" {
		t.Fatalf("invalid CA key PEM block: %v", keyBlock)
	}

	if _, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes); err != nil {
		t.Fatalf("failed to parse CA private key: %v", err)
	}
}

func TestGenerateLeafCert(t *testing.T) {
	caPair, err := GenerateCA()
	if err != nil {
		t.Fatalf("GenerateCA failed: %v", err)
	}

	opts := CertificateOptions{
		CommonName: "caduceus-agent",
		SANs:       []string{"localhost", "caduceus-agent"},
		IPs:        []net.IP{net.ParseIP("127.0.0.1"), net.IPv6loopback},
		Validity:   48 * time.Hour,
	}

	leafPair, err := GenerateLeafCert(caPair, opts)
	if err != nil {
		t.Fatalf("GenerateLeafCert failed: %v", err)
	}

	if len(leafPair.CertPEM) == 0 || len(leafPair.KeyPEM) == 0 {
		t.Fatal("GenerateLeafCert returned empty certificate or key PEM")
	}

	leafCertBlock, _ := pem.Decode(leafPair.CertPEM)
	if leafCertBlock == nil || leafCertBlock.Type != "CERTIFICATE" {
		t.Fatalf("invalid leaf certificate PEM block: %v", leafCertBlock)
	}

	leafCert, err := x509.ParseCertificate(leafCertBlock.Bytes)
	if err != nil {
		t.Fatalf("failed to parse leaf certificate: %v", err)
	}

	if leafCert.IsCA {
		t.Error("expected leaf certificate to have IsCA = false")
	}
	if leafCert.Subject.CommonName != opts.CommonName {
		t.Errorf("expected CommonName %q, got %q", opts.CommonName, leafCert.Subject.CommonName)
	}
	if len(leafCert.DNSNames) != 2 || leafCert.DNSNames[0] != "localhost" || leafCert.DNSNames[1] != "caduceus-agent" {
		t.Errorf("unexpected DNSNames: %v", leafCert.DNSNames)
	}
	if len(leafCert.IPAddresses) != 2 {
		t.Errorf("expected 2 IP addresses, got %d", len(leafCert.IPAddresses))
	}

	// Verify key usages for mTLS
	if leafCert.KeyUsage&x509.KeyUsageDigitalSignature == 0 {
		t.Error("expected KeyUsageDigitalSignature on leaf certificate")
	}
	hasClientAuth := false
	hasServerAuth := false
	for _, usage := range leafCert.ExtKeyUsage {
		if usage == x509.ExtKeyUsageClientAuth {
			hasClientAuth = true
		}
		if usage == x509.ExtKeyUsageServerAuth {
			hasServerAuth = true
		}
	}
	if !hasClientAuth || !hasServerAuth {
		t.Errorf("expected both ClientAuth and ServerAuth ExtKeyUsage, got: %v", leafCert.ExtKeyUsage)
	}

	// Cryptographic chain verification against CA
	caCertBlock, _ := pem.Decode(caPair.CertPEM)
	caCert, err := x509.ParseCertificate(caCertBlock.Bytes)
	if err != nil {
		t.Fatalf("failed to parse CA certificate: %v", err)
	}

	roots := x509.NewCertPool()
	roots.AddCert(caCert)

	verifyOpts := x509.VerifyOptions{
		Roots:     roots,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
	}
	if _, err := leafCert.Verify(verifyOpts); err != nil {
		t.Fatalf("cryptographic verification failed: %v", err)
	}

	leafKeyBlock, _ := pem.Decode(leafPair.KeyPEM)
	if leafKeyBlock == nil || leafKeyBlock.Type != "PRIVATE KEY" {
		t.Fatalf("invalid leaf key PEM block: %v", leafKeyBlock)
	}
	if _, err := x509.ParsePKCS8PrivateKey(leafKeyBlock.Bytes); err != nil {
		t.Fatalf("failed to parse leaf private key: %v", err)
	}
}

func TestGenerateLeafCert_DefaultValidity(t *testing.T) {
	caPair, err := GenerateCA()
	if err != nil {
		t.Fatalf("GenerateCA failed: %v", err)
	}

	opts := CertificateOptions{
		CommonName: "caduceus-peer",
		Validity:   0, // Should default to 1 year (~365 days)
	}

	leafPair, err := GenerateLeafCert(caPair, opts)
	if err != nil {
		t.Fatalf("GenerateLeafCert failed with zero validity: %v", err)
	}

	block, _ := pem.Decode(leafPair.CertPEM)
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("failed to parse certificate: %v", err)
	}

	duration := cert.NotAfter.Sub(cert.NotBefore)
	// Default is 365 days + 1 min backdate
	if duration < 364*24*time.Hour || duration > 366*24*time.Hour {
		t.Errorf("expected validity ~365 days, got %v", duration)
	}
}

func TestGenerateLeafCert_InvalidInputs(t *testing.T) {
	opts := CertificateOptions{CommonName: "agent"}

	// Empty CertPEM
	_, err := GenerateLeafCert(&KeyPair{CertPEM: nil, KeyPEM: []byte("key")}, opts)
	if err == nil {
		t.Error("expected error with empty CertPEM, got nil")
	}

	// Invalid CertPEM Block Type
	wrongCertPEM := pem.EncodeToMemory(&pem.Block{Type: "WRONG TYPE", Bytes: []byte("dummy")})
	_, err = GenerateLeafCert(&KeyPair{CertPEM: wrongCertPEM, KeyPEM: []byte("key")}, opts)
	if err == nil {
		t.Error("expected error with wrong CertPEM block type, got nil")
	}

	// Empty KeyPEM
	validCAPair, err := GenerateCA()
	if err != nil {
		t.Fatalf("GenerateCA failed: %v", err)
	}

	_, err = GenerateLeafCert(&KeyPair{CertPEM: validCAPair.CertPEM, KeyPEM: nil}, opts)
	if err == nil {
		t.Error("expected error with empty KeyPEM, got nil")
	}

	// Invalid KeyPEM Block Type
	wrongKeyPEM := pem.EncodeToMemory(&pem.Block{Type: "WRONG KEY TYPE", Bytes: []byte("dummy")})
	_, err = GenerateLeafCert(&KeyPair{CertPEM: validCAPair.CertPEM, KeyPEM: wrongKeyPEM}, opts)
	if err == nil {
		t.Error("expected error with wrong KeyPEM block type, got nil")
	}
}
