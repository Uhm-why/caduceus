package trust

import (
	"errors"
	"time"
)

// TrustedCert represents a parsed CA certificate within the trust bundle,
// including its identity metadata, validity window, fingerprint, and whether
// it corresponds to the local node's private key.
type TrustedCert struct {
	SubjectCN    string
	IssuerCN     string
	SerialNumber string
	NotBefore    time.Time
	NotAfter     time.Time
	Fingerprint  string
	IsLocalRoot  bool
}

var (
	ErrInvalidPEM            = errors.New("the supplied bytes do not contain a valid PEM block with type `CERTIFICATE`")
	ErrNotCA                 = errors.New("the certificate has `BasicConstraints.IsCA` == false or lacks x509.KeyUsageCertSign in its KeyUsage bitmask")
	ErrCertExpired           = errors.New("the certificates validity window (`NotBefore` / `NotAfter`) does not encompass `time.Now()`")
	ErrCertAlreadyExists     = errors.New("a certificate with an identical SHA-256 fingerprint is already present in the bundle")
	ErrCertNotFound          = errors.New("attempting to remove a fingerprint that does not exist in the bundle")
	ErrCannotRemoveLocalRoot = errors.New("attempting to remove the root CA corresponding to the local node's private key")
)
