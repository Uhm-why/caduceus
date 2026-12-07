package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg == nil {
		t.Fatal("expected non-nil default config")
	}

	if cfg.MaxFrameSize != 10*1024*1024 {
		t.Errorf("expected 10MB max frame size, got %d", cfg.MaxFrameSize)
	}
	if cfg.HandshakeTimeout != 5*time.Second {
		t.Errorf("expected 5s handshake timeout, got %v", cfg.HandshakeTimeout)
	}
	if cfg.DialTimeout != 5*time.Second {
		t.Errorf("expected 5s dial timeout, got %v", cfg.DialTimeout)
	}
	if cfg.IdleTimeout != 60*time.Second {
		t.Errorf("expected 60s idle timeout, got %v", cfg.IdleTimeout)
	}
	if cfg.KeepAlive != 15*time.Second {
		t.Errorf("expected 15s keepalive, got %v", cfg.KeepAlive)
	}
}

func TestConfig_Validate(t *testing.T) {
	validBase := func() *Config {
		cfg := DefaultConfig()
		cfg.ListenAddress = ":8443"
		return cfg
	}

	t.Run("ValidListenerConfig", func(t *testing.T) {
		cfg := validBase()
		if err := cfg.Validate(); err != nil {
			t.Fatalf("expected valid config, got error: %v", err)
		}
	})

	t.Run("ValidClientConfig", func(t *testing.T) {
		cfg := DefaultConfig()
		cfg.PeerAddress = "127.0.0.1:8443"
		cfg.PeerSAN = "caduceus-agent"
		if err := cfg.Validate(); err != nil {
			t.Fatalf("expected valid client config, got error: %v", err)
		}
	})

	t.Run("MissingNetworkMode", func(t *testing.T) {
		cfg := validBase()
		cfg.ListenAddress = ""
		cfg.PeerAddress = ""
		err := cfg.Validate()
		if !errors.Is(err, ErrMissingNetworkMode) {
			t.Errorf("expected ErrMissingNetworkMode, got %v", err)
		}
	})

	t.Run("ClientMissingPeerSAN", func(t *testing.T) {
		cfg := validBase()
		cfg.PeerAddress = "127.0.0.1:8443"
		cfg.PeerSAN = ""
		err := cfg.Validate()
		if !errors.Is(err, ErrMissingPeerSAN) {
			t.Errorf("expected ErrMissingPeerSAN, got %v", err)
		}
	})

	t.Run("ClientInvalidDialTimeout", func(t *testing.T) {
		cfg := validBase()
		cfg.PeerAddress = "127.0.0.1:8443"
		cfg.PeerSAN = "caduceus-agent"
		cfg.DialTimeout = 0
		err := cfg.Validate()
		if !errors.Is(err, ErrInvalidTimeout) {
			t.Errorf("expected ErrInvalidTimeout, got %v", err)
		}
	})

	t.Run("MissingCertPaths", func(t *testing.T) {
		tests := []struct {
			name   string
			mutate func(c *Config)
			err    error
		}{
			{"TLSCertPath", func(c *Config) { c.TLSCertPath = "" }, ErrMissingCertPath},
			{"TLSKeyPath", func(c *Config) { c.TLSKeyPath = "" }, ErrMissingKeyPath},
			{"CAPath", func(c *Config) { c.CAPath = "" }, ErrMissingCAPath},
			{"MailboxPath", func(c *Config) { c.MailboxPath = "" }, ErrMissingMailboxPath},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				cfg := validBase()
				tc.mutate(cfg)
				err := cfg.Validate()
				if !errors.Is(err, tc.err) {
					t.Errorf("expected %v, got %v", tc.err, err)
				}
			})
		}
	})

	t.Run("InvalidTimeouts", func(t *testing.T) {
		tests := []struct {
			name   string
			mutate func(c *Config)
		}{
			{"HandshakeTimeout", func(c *Config) { c.HandshakeTimeout = -1 }},
			{"IdleTimeout", func(c *Config) { c.IdleTimeout = 0 }},
			{"KeepAlive", func(c *Config) { c.KeepAlive = 0 }},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				cfg := validBase()
				tc.mutate(cfg)
				err := cfg.Validate()
				if !errors.Is(err, ErrInvalidTimeout) {
					t.Errorf("expected ErrInvalidTimeout, got %v", err)
				}
			})
		}
	})

	t.Run("InvalidMaxFrameSize", func(t *testing.T) {
		cfg := validBase()
		cfg.MaxFrameSize = 0
		err := cfg.Validate()
		if !errors.Is(err, ErrInvalidMaxFrameSize) {
			t.Errorf("expected ErrInvalidMaxFrameSize, got %v", err)
		}
	})

	t.Run("InvalidCompactorLines", func(t *testing.T) {
		cfg := validBase()
		cfg.Compactor.MaxLines = 50
		cfg.Compactor.HeadLines = 25
		cfg.Compactor.TailLines = 30 // HeadLines + TailLines (55) >= MaxLines (50)
		err := cfg.Validate()
		if !errors.Is(err, ErrInvalidCompactorLines) {
			t.Errorf("expected ErrInvalidCompactorLines, got %v", err)
		}
	})

	t.Run("MissingSpilloverDirWhenEnabled", func(t *testing.T) {
		cfg := validBase()
		cfg.Compactor.EnableSpill = true
		cfg.Compactor.SpilloverDir = ""
		err := cfg.Validate()
		if !errors.Is(err, ErrMissingSpilloverDir) {
			t.Errorf("expected ErrMissingSpilloverDir, got %v", err)
		}
	})
}

func TestDuration_JSON(t *testing.T) {
	t.Run("UnmarshalValid", func(t *testing.T) {
		data := []byte(`"15s"`)
		var d Duration
		if err := json.Unmarshal(data, &d); err != nil {
			t.Fatalf("unexpected unmarshal error: %v", err)
		}
		if d.Duration() != 15*time.Second {
			t.Errorf("expected 15s, got %v", d.Duration())
		}
	})

	t.Run("UnmarshalInvalid", func(t *testing.T) {
		data := []byte(`"not-a-duration"`)
		var d Duration
		if err := json.Unmarshal(data, &d); err == nil {
			t.Error("expected error unmarshaling invalid duration, got nil")
		}
	})

	t.Run("MarshalValid", func(t *testing.T) {
		d := Duration(30 * time.Minute)
		bytes, err := json.Marshal(d)
		if err != nil {
			t.Fatalf("unexpected marshal error: %v", err)
		}
		if string(bytes) != `"30m0s"` {
			t.Errorf("expected \"30m0s\", got %s", string(bytes))
		}
	})
}

func TestLoadFile(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.json")

	content := `{
		"listen_address": ":9443",
		"peer_san": "remote-agent",
		"handshake_timeout": "25s",
		"compactor": {
			"max_lines": 200,
			"head_lines": 30,
			"tail_lines": 50
		}
	}`

	if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write test config: %v", err)
	}

	cfg := DefaultConfig()
	if err := LoadFile(configPath, cfg); err != nil {
		t.Fatalf("LoadFile failed: %v", err)
	}

	if cfg.ListenAddress != ":9443" {
		t.Errorf("expected ListenAddress ':9443', got %q", cfg.ListenAddress)
	}
	if cfg.PeerSAN != "remote-agent" {
		t.Errorf("expected PeerSAN 'remote-agent', got %q", cfg.PeerSAN)
	}
	if cfg.HandshakeTimeout != 25*time.Second {
		t.Errorf("expected HandshakeTimeout 25s, got %v", cfg.HandshakeTimeout)
	}
	if cfg.Compactor.MaxLines != 200 {
		t.Errorf("expected Compactor.MaxLines 200, got %d", cfg.Compactor.MaxLines)
	}
}

func TestResolveConfigFile(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.json")
	if err := os.WriteFile(configPath, []byte("{}"), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	t.Run("ResolveFromDirectory", func(t *testing.T) {
		filePath, baseDir, found := ResolveConfigFile(tmpDir)
		if !found {
			t.Error("expected config.json to be found in directory")
		}
		if filePath != configPath {
			t.Errorf("expected %s, got %s", configPath, filePath)
		}
		if baseDir != tmpDir {
			t.Errorf("expected %s, got %s", tmpDir, baseDir)
		}
	})

	t.Run("ResolveFromFilePath", func(t *testing.T) {
		filePath, baseDir, found := ResolveConfigFile(configPath)
		if !found {
			t.Error("expected direct config.json file to be found")
		}
		if filePath != configPath {
			t.Errorf("expected %s, got %s", configPath, filePath)
		}
		if baseDir != tmpDir {
			t.Errorf("expected %s, got %s", tmpDir, baseDir)
		}
	})

	t.Run("NonExistentCustomPath", func(t *testing.T) {
		missing := filepath.Join(tmpDir, "missing", "config.json")
		filePath, _, found := ResolveConfigFile(missing)
		if found {
			t.Error("expected missing config to report found = false")
		}
		if filePath != missing {
			t.Errorf("expected %s, got %s", missing, filePath)
		}
	})
}
