# Caduceus: Agent Development Guidelines

## Project Philosophy
- **Zero External Dependencies:** Built 100% with the Go standard library. Do not introduce third-party modules to `go.mod`.
- **Zero-Dependency Static Binary:** Must compile cleanly with `CGO_ENABLED=0 go build ./cmd/caduceus`.
- **Peer-to-Peer Symmetry:** Every Caduceus node is functionally identical (possesses CA, leaf cert, key, mailbox, and spillover); runtime flags determine whether a node listens (`-listen`) or connects (`-ip`).
- **Clean-Room Code Policy:** The repository author writes the code. Agents must focus on architecture, logic flow, mechanical breakdowns, and review unless explicitly instructed to write code or test suites.

## Verification & Quality Gates
Before declaring any task or PR complete, all quality gates must pass locally:
1. `go test -count=1 -race ./...` (all tests passing across all packages)
2. `go vet ./...` (zero warnings or errors)
3. `gofmt -l .` (zero unformatted files)

## Cross-Platform Constraints
- Code must support Linux (`aarch64`, `x86_64`), macOS, and Windows.
- Windows filesystems (NTFS/FAT32) do not implement POSIX permission bitmasks (`0600`, `0644`). Any test verifying exact octal file modes must be guarded with `if runtime.GOOS != "windows"`.
- All path operations must use `path/filepath` (not raw string concatenation or `/`) to preserve Windows backslash handling.

## Architecture & Subsystems
- `cmd/caduceus/`: CLI entrypoint, flag parsing, and subcommand dispatch (`init`, `trust`, `auth`).
- `internal/config/`: Configuration precedence (`Flags > config.json > Hardcoded Defaults`) and invariant validation in `Validate()`.
- `internal/pki/`: In-memory Ed25519 root CA and X.509 v3 leaf certificate generation with PEM encoding.
- `internal/mailbox/`: Cross-platform Maildir spool (`tmp/`, `new/`, `cur/`) with atomic rename promotion and fsync durability.
- `internal/compactor/`: Deterministic context reduction pipeline (ANSI stripping, run-length line deduping, head-tail spillover windowing, TTL age pruning, and idempotent deletion).
- `internal/task/`: Delegated task execution lifecycle state machine (`Queued`, `Running`, `Completed`, `Failed`, `Aborted`), context cancellation registry, and durable Maildir event dispatch.
- `internal/peer/`: Wire framing, bidirectional mTLS 1.3 state machine, capability handshake, and remote JSON-RPC multiplexing.
- `internal/mcp/`: Stdio JSON-RPC 2.0 Model Context Protocol server exposing the 12 built-in agent tools to host environments.
- `internal/trust/`: Multi-node CA trust bundle management (PEM loading, SHA-256 fingerprinting, deduplication, atomic add/remove).
- `internal/auth/`: Thread-safe, policy-based authorization engine (allow/greylist/deny evaluation, glob rule matching, atomic `policy.json` persistence) and human-in-the-loop OTP authorization lifecycle (generation, constant-time verification, brute-force lockout, TTL expiration).
