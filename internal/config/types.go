package config

import (
	"time"

	"github.com/Uhm-why/caduceus/internal/compactor"
)

// Duration wraps time.Duration to enable JSON string marshaling and unmarshaling
// using standard Go duration formats (e.g., "5s", "1m").
type Duration time.Duration

// fileCompactorConfig maps JSON fields from config.json to compactor.Config.
type fileCompactorConfig struct {
	MaxLines     *int    `json:"max_lines"`
	HeadLines    *int    `json:"head_lines"`
	TailLines    *int    `json:"tail_lines"`
	SpilloverDir *string `json:"spillover_dir"`
	EnableSpill  *bool   `json:"enable_spill"`
}

// Config defines the complete runtime configuration for a Caduceus node.
type Config struct {
	// ListenAddress is the TCP address to bind for incoming peer connections (e.g., ":8443").
	ListenAddress string
	// PeerAddress is the remote peer host:port dialed in client mode.
	PeerAddress string

	// TLSCertPath is the file path to the node's TLS certificate PEM.
	TLSCertPath string
	// TLSKeyPath is the file path to the node's TLS private key PEM.
	TLSKeyPath string
	// CAPath is the file path to the shared Certificate Authority PEM.
	CAPath string
	// PeerSAN is the expected Subject Alternative Name (SAN) for peer validation.
	PeerSAN string
	// MailboxPath is the directory path for the node's Maildir spool.
	MailboxPath string
	// PolicyPath is the file path to the authorization policy JSON.
	PolicyPath string

	// HandshakeTimeout is the maximum duration allowed to complete capability negotiation.
	HandshakeTimeout time.Duration
	// DialTimeout is the maximum duration allowed for outbound TCP dials.
	DialTimeout time.Duration
	// IdleTimeout is the duration after which an inactive connection is closed.
	IdleTimeout time.Duration
	// KeepAlive is the interval between TCP keepalive probes.
	KeepAlive time.Duration

	// MaxFrameSize is the maximum permitted size in bytes for a JSON-RPC wire frame.
	MaxFrameSize int
	// Compactor contains settings for context reduction and disk spillover.
	Compactor compactor.Config
}

// fileConfig takes the Config and applies JSON tags for marshaling and unmarshaling config.json.
type fileConfig struct {
	ListenAddress *string `json:"listen_address"`
	PeerAddress   *string `json:"peer_address"`

	TLSCertPath *string `json:"cert_path"`
	TLSKeyPath  *string `json:"key_path"`
	CAPath      *string `json:"ca_path"`
	PeerSAN     *string `json:"peer_san"`
	MailboxPath *string `json:"mailbox_path"`
	PolicyPath  *string `json:"policy_path"`

	HandshakeTimeout *Duration `json:"handshake_timeout"`
	DialTimeout      *Duration `json:"dial_timeout"`
	IdleTimeout      *Duration `json:"idle_timeout"`
	KeepAlive        *Duration `json:"keep_alive"`

	MaxFrameSize *int                 `json:"max_frame_size"`
	Compactor    *fileCompactorConfig `json:"compactor"`
}
