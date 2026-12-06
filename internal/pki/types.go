// Package pki provides in-memory Public Key Infrastructure (PKI) utilities
// for generating Ed25519 root Certificate Authorities and X.509 leaf certificates
// for mutual TLS (mTLS 1.3) authentication.
package pki

import (
	"net"
	"time"
)

// CertificateOptions configures identity, SANs, IP constraints, and validity
// for subordinate leaf certificate issuance.
type CertificateOptions struct {
	CommonName string
	SANs       []string
	IPs        []net.IP
	Validity   time.Duration
}

// KeyPair holds corresponding PEM-encoded certificate and private key bytes.
type KeyPair struct {
	CertPEM []byte
	KeyPEM  []byte
}
