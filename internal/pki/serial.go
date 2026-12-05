package pki

import (
	"crypto/rand"
	"math/big"
)

// generateSerialNumber generates a cryptographically secure 128-bit random serial number
// for X.509 certificate creation.
func generateSerialNumber() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return nil, err
	}

	return serial, nil
}
