package pki

import (
	"net"
	"time"
)

type CertificateOptions struct {
	CommonName string
	SANs       []string
	IPs        []net.IP
	Validity   time.Duration
}

type KeyPair struct {
	CertPEM []byte
	KeyPEM  []byte
}
