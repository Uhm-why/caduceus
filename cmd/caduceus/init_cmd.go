package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/Uhm-why/caduceus/internal/config"
	"github.com/Uhm-why/caduceus/internal/pki"
)

// executeInit provisions the directory tree, default configuration file, and Ed25519
// root CA and leaf certificate credentials in targetDir. It returns an error if ca.key
// already exists to prevent clobbering an active installation.
func executeInit(targetDir string) error {
	if targetDir == "" {
		targetDir = config.DefaultConfigDir()
	}

	cleanPath := filepath.Clean(targetDir)
	mailPath := filepath.Join(cleanPath, "mailbox")
	tmpMailPath := filepath.Join(mailPath, "tmp")
	newMailPath := filepath.Join(mailPath, "new")
	curMailPath := filepath.Join(mailPath, "cur")
	spilloverPath := filepath.Join(cleanPath, "spillover")
	configPath := filepath.Join(cleanPath, "config.json")

	if _, err := os.Stat(filepath.Join(cleanPath, "ca.key")); err == nil {
		return errors.New("configuration directory already initialized (ca.key exists)")
	}

	err := os.MkdirAll(cleanPath, 0700)
	if err != nil {
		return err
	}

	err = os.MkdirAll(tmpMailPath, 0700)
	if err != nil {
		return err
	}

	err = os.MkdirAll(newMailPath, 0700)
	if err != nil {
		return err
	}

	err = os.MkdirAll(curMailPath, 0700)
	if err != nil {
		return err
	}

	err = os.MkdirAll(spilloverPath, 0700)
	if err != nil {
		return err
	}

	if _, err := os.Stat(configPath); errors.Is(err, os.ErrNotExist) {

		defaultJSON := `{
		"listen_address": ":8443",
		"peer_san": "caduceus-agent"
		}
		`

		if err := os.WriteFile(configPath, []byte(defaultJSON), 0644); err != nil {
			return err
		}
	}

	caPair, err := pki.GenerateCA()
	if err != nil {
		return err
	}

	err = os.WriteFile(filepath.Join(cleanPath, "ca.key"), caPair.KeyPEM, 0600)
	if err != nil {
		return err
	}

	err = os.WriteFile(filepath.Join(cleanPath, "ca.pem"), caPair.CertPEM, 0644)
	if err != nil {
		return err
	}

	opts := pki.CertificateOptions{
		CommonName: "caduceus-agent",
		SANs:       []string{"caduceus-agent", "localhost"},
		IPs:        []net.IP{net.ParseIP("127.0.0.1"), net.IPv6loopback},
		Validity:   365 * 24 * time.Hour,
	}

	leafPair, err := pki.GenerateLeafCert(caPair, opts)
	if err != nil {
		return err
	}

	err = os.WriteFile(filepath.Join(cleanPath, "key.pem"), leafPair.KeyPEM, 0600)
	if err != nil {
		return err
	}

	err = os.WriteFile(filepath.Join(cleanPath, "cert.pem"), leafPair.CertPEM, 0644)
	if err != nil {
		return err
	}

	return nil
}

// runInit dispatches the "init" subcommand from the CLI, parsing optional target
// directory arguments and executing filesystem bootstrap.
func runInit(args []string) {
	targetDir := config.DefaultConfigDir()
	if len(args) > 0 && args[0] != "" {
		targetDir = args[0]
	}

	err := executeInit(targetDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error while initializing caduceus: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Initialized Caduceus environment at: %s\n", targetDir)
}
