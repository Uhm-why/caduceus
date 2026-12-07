# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0) and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.2.0] - 2026-12-07

### Added

- **Subsystem Benchmarking Suite**: Comprehensive `testing.B` benchmark harnesses with heap allocation profiling across `internal/compactor`, `internal/mailbox`, `internal/peer`, and `internal/auth`. Includes top-level `make bench` target for repeatable allocation and latency profiling.
- **Human-in-the-Loop OTP Verification Tool (`agent_auth_verify`)**: 13th built-in Model Context Protocol tool allowing local agents and operators to submit OTP authorization tokens to approve greylisted challenges directly via stdio MCP.
- **Dynamic Policy Startup Wiring**: Server boot automatically loads and enforces `policy.json` via `-policy` CLI flag, `policy_path` configuration, or default location (`~/.config/caduceus/policy.json`), ensuring rules configured by `caduceus auth allow/deny` are enforced by live daemon sessions.
- **Greylist Token Dispatch Resolution**: Added optional `Token` parameter to `task.TaskDispatchRequest`. Dispatches submitted with valid OTP tokens or prior approval are authorized and executed immediately.
- **Live Task Cancellation Contexts**: Dispatched tasks now bind live context cancellation handles (`Task.CancelContext()`, `Task.SetCancelContext()`), ensuring task abort signals propagate to executing workers.

### Fixed

- **Message Acknowledgment Semantics**: Inbound peer messages in `internal/peer/session.go` return explicit JSON-RPC errors if disk persistence fails, preventing false-positive delivery acknowledgments on disk errors.
- **Task Dispatch Rollback**: Task dispatch in `internal/task/manager.go` rolls back in-memory registrations if mailbox persistence fails.
- **Maildir Crash Durability Promotion**: `internal/mailbox/maildir.go` promotes messages from `new/` to `cur/` upon `Drain()`, adhering to the Unix Maildir specification and preventing message loss on mid-read process terminations.
- **Terminal Task State Invariants**: `Complete()` and `Fail()` in `internal/task/manager.go` explicitly reject transitions on tasks that are in `TaskStateAborted`, preventing late worker completions from overwriting operator cancellations.

## [1.1.0] - 2026-12-07

### Added

- **Modular PKI Engine (`internal/pki`)**: Pure in-memory cryptographic subsystem for generating Ed25519 root Certificate Authorities and subordinate X.509 v3 leaf certificates with zero filesystem side effects. Includes comprehensive in-memory test suite (`pki_test.go`) validating certificate chains, SANs, and IP constraints.
- **Dedicated CLI Subcommand (`cmd/caduceus/init_cmd.go`)**: Extracted environment and filesystem initialization from the configuration package into a dedicated CLI command, featuring an idempotency guard preventing accidental credential overwrite and complete filesystem test coverage (`init_cmd_test.go`).
- **Task Orchestration Engine (`internal/task`)**: Standalone state machine package managing the delegated task execution lifecycle (`Queued`, `Running`, `Completed`, `Failed`, `Aborted`), context cancellation registries, Maildir event dispatch, and thread-safe status reporting via `Task.StatusResponse()`.
- **Model Context Protocol Server (`internal/mcp`)**: Extracted the stdio JSON-RPC 2.0 host agent interface from `internal/peer` into an independent package, cleanly separating the tool catalog (`tools.go`), protocol wire definitions (`types.go`), and runtime server loop (`bridge.go`). Includes full stream test suite (`bridge_test.go`).
- **Runtime Configuration Test Suite (`internal/config/config_test.go`)**: Exhaustive unit test suite covering configuration validation invariants, default fallbacks, custom JSON duration parsing, and multi-directory resolution.
- **Dedicated `types.go` Architecture**: Standardized dedicated `types.go` definitions across all 9 internal packages (`auth`, `compactor`, `config`, `mailbox`, `mcp`, `peer`, `pki`, `task`, `trust`).

### Changed

- **Package Architecture & Decoupling**: Completely decoupled `internal/peer` from host agent interfaces and task state machines. `internal/peer` is now strictly focused on mTLS 1.3 transport, binary framing, keepalives, and remote RPC multiplexing.
- **Pure Declarative Configuration (`internal/config`)**: Stripped legacy crypto initialization logic from `internal/config`, leaving it purely focused on configuration resolution, flag parsing, and invariant validation.
- **Acyclic Dependency Hierarchy**: Enforced unidirectional import relationships across the entire repository (`pki`, `mailbox`, `compactor` -> `task` -> `peer` -> `mcp` -> `cmd/caduceus`).

## [1.0.1] - 2026-11-30

### Fixed
- Improved error messaging in MCP bridge when attempting peer operations without an active connection or `-ip` target.
- Upgraded all 12 MCP tool definitions with front-loaded action verbs and lifecycle semantics.
- Lowered minimum Go version in `go.mod` to `1.24.0` for broader container and toolchain compatibility.

## [1.0.0] - 2026-11-30

### Added

- Multi-node physical hardware verification over local LAN mTLS 1.3 between independent ARM64 Linux nodes (Apple M2 MacBook Pro <-> Raspberry Pi 5).
- Dead-letter quarantine spool (`internal/mailbox`): malformed or corrupted JSON messages are atomically moved to `quarantine/`, preventing spool poisoning and infinite log loops.
- Production container sandbox packaging (`Dockerfile`, `.dockerignore`) running unprivileged (`uid=1000`) on Alpine Linux (~15MB image footprint).
- Two-node container mesh simulation configuration (`docker-compose.yml`) with automated mutual trust cross-import and persistent volume storage.
- Formal MCP host client configuration guides in `README.md` for Hermes Agent, Claude Desktop, and Zed Editor.
- Production binary strip pipeline in `Makefile` (`-ldflags="-s -w" -trimpath`), reducing static binary footprint by ~32.2% (from 8.7MB to 5.9MB).
- Allocation and performance benchmarks in `internal/mailbox/maildir_test.go`.

### Changed

- Network Framing (`internal/peer/session.go`): Integrated `bufio.Writer` to batch payload and newline delimiters into a single TLS record, eliminating per-frame heap allocations.
- Frame Routing (`internal/peer/session.go`): Deferred `bytes.Clone()` in `readLoop()` so pings, handshakes, dispatch requests, and malformed frames incur zero heap copying.
- Struct Alignment & GC Tuning (`internal/peer/session.go`): Reordered `Session` fields to group pointer-bearing members first, reducing garbage collector scan boundary from 216 bytes to 136 bytes (-37%).
- Stdio MCP Bridge (`internal/peer/mcp_bridge.go`): Buffered standard output response writer, eliminating per-tool-response slice reallocations.
- ANSI Compactor (`internal/compactor/ansi.go`): Added SIMD vector fast-path (`strings.IndexByte`) executing in ~2ns on clean lines, bypassing the regex state machine on non-ANSI output.
- Line Deduplication (`internal/compactor/dedupe.go`): Preallocated slice capacity based on input line count, eliminating `runtime.growslice` churn.
- Mailbox Spooling (`internal/mailbox/maildir.go`): Preallocated slice bounds in `Drain()` and transitioned to stack-local struct deserialization (`var msg Message`).
- Syscall Caching (`internal/mailbox/maildir.go`): Cached process PID in `Maildir` struct, eliminating `SYS_getpid` context switches on every disk message enqueue.
- Graceful Shutdown (`cmd/caduceus/main.go`): Added non-blocking OS signal selector to ensure immediate sub-second exit on SIGTERM.

## [0.3.0] - 2026-11-27

### Added

- Greylist Execution Security engine (`internal/auth`) providing policy-based task authorization with a tri-state decision model (`allow`, `greylist`, `deny`).
- Thread-safe policy evaluation engine (`internal/auth/policy.go`) using shell-style glob pattern matching (`path.Match`) with override-prepend rule precedence (newest operator decision wins).
- Atomic `policy.json` persistence (`LoadPolicy`/`SavePolicy`) with human-readable JSON policy action serialization and safe fallback to default policy when unconfigured.
- Human-in-the-loop authorization manager (`internal/auth/manager.go`) implementing one-time password (OTP) challenge/response using `crypto/rand` and constant-time verification via `crypto/subtle`.
- Brute-force lockout: pending authorizations are automatically denied after 3 failed OTP verification attempts.
- Protocol-level enforcement in `internal/peer/session.go` gating `agent/task/dispatch` against the authorization policy, tied to the peer's mTLS-verified SAN identity.
- Out-of-band OTP delivery: challenge tokens are never written to the Maildir mailbox, and are instead surfaced only via the local operator console, preventing token leakage to local file readers.
- CLI operator subcommands (`caduceus auth rules`, `caduceus auth allow <pattern>`, `caduceus auth deny <pattern>`, `caduceus auth remove <pattern>`, `caduceus auth pending`) for managing standing policy rules and inspecting active authorization challenges.
- Comprehensive unit test suite for the authorization engine covering policy evaluation, override precedence, OTP lifecycle, concurrency stress testing under the Go race detector, and policy file persistence round-trips.

## [0.2.0] - 2026-11-20

### Added

- Automated Trust Management engine (`internal/trust`) supporting PEM CA bundle loading, X.509 validation, SHA-256 fingerprinting, duplicate detection, and atomic file commits.
- Local Root CA protection preventing accidental removal of the local node's root CA.
- CLI trust management subcommands (`caduceus trust list`, `caduceus trust add <cert.pem>`, and `caduceus trust remove <fingerprint>`).
- Comprehensive unit test suite for trust lifecycle management under concurrency race detection (`internal/trust/trust_test.go`).

### Changed

- Modernized filesystem error checking across the codebase from legacy `os.IsNotExist` to `errors.Is(err, os.ErrNotExist)`.

## [0.1.0] - 2026-11-02

### Added

- Bidirectional mTLS 1.3 transport using Ed25519 and Curve25519.
- Pure Go cryptographic node bootstrap (`caduceus init`) generating 10-year Root CA and 1-year leaf certificates.
- Cross-platform Maildir message spooling (`tmp/`, `new/`, `cur/`).
- Deterministic Context Compactor (ANSI stripping, RLE line collapsing, spillover windowing with TTL cleanup).
- Built-in MCP Server providing 10 tools across Direct Messaging, Consultative Review, Task Delegation, and Discovery.
- Multi-OS CI matrix across Ubuntu, macOS, and Windows with concurrency race detection.
- Supply chain automation with Dependabot, govulncheck, and golangci-lint v2.
- Repository governance files (CHANGELOG.md, SECURITY.md, CONTRIBUTING.md, CODE_OF_CONDUCT.md, PR and issue templates).
