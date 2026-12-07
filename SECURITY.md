# Security Policy

## Supported Versions

Caduceus follows Semantic Versioning. Security patches and vulnerability fixes are released for the current major/minor release stream.

| Version | Supported          |
| :------ | :----------------- |
| 1.2.x   | :white_check_mark: |
| 1.1.x   | :white_check_mark: |
| 1.0.x   | :white_check_mark: |
| < 1.0.0 | :x:                |

---

## Security Architecture & Defensive Invariants

Caduceus is engineered with a defense-in-depth posture specifically designed for autonomous AI agent networks:

1. **Zero-Trust Network Transport (mTLS 1.3 Exclusively)**:
   - Caduceus enforces TLS 1.3 exclusively (`tls.VersionTLS13`). TLS 1.2 and older cipher suites are physically rejected.
   - Nodes authenticate using hardware-grade Ed25519 keypairs embedded in RFC 5280 compliant X.509 v3 certificates.
   - Unauthenticated or invalid frames are never parsed or injected into the message spool before cryptographic handshake verification.

2. **Human-in-the-Loop Greylist Execution Defense**:
   - High-impact or untrusted tool invocations trigger an out-of-band One-Time Password (OTP) challenge on the local operator console (`caduceus auth`).
   - Challenge tokens are kept strictly in-memory and are never written to the Maildir spool or transmitted to remote peers.
   - Constant-time verification (`crypto/subtle.ConstantTimeCompare`) prevents timing-side-channel attacks.
   - Automatic brute-force lockout: challenges are permanently revoked after 3 failed OTP verification attempts.

3. **Spool Isolation & Dead-Letter Quarantine**:
   - All message exchanges utilize the Unix Maildir standard with atomic filesystem renames and `fsync` durability.
   - Corrupted, malformed, or oversized envelopes are atomically isolated into a `quarantine/` directory, preventing spool poisoning or crash loops.

4. **Context Compaction & Resource Exhaustion Defense**:
   - Built-in multi-stage compactor automatically truncates oversized terminal or tool outputs with strict head-tail windowing and disk spillover, preventing memory exhaustion and context poisoning.

5. **Zero External Dependencies**:
   - Caduceus is built 100% with the Go standard library (`go.mod` contains 0 third-party dependencies). This eliminates supply chain poisoning, dependency confusion, and transitive CVE risks.

---

## Reporting a Vulnerability

We take the security of Caduceus seriously. If you discover or suspect a security vulnerability, please do **NOT** open a public issue.

### Preferred Method: GitHub Private Security Advisories
1. Navigate to the repository's **Security** tab: [Security Advisories](https://github.com/Uhm-why/caduceus/security/advisories).
2. Click **Report a vulnerability** to open a private advisory draft.
3. Include:
   - A detailed description of the vulnerability and attack vector.
   - Affected versions and configurations.
   - Proof of Concept (PoC) code or reproduction steps.
   - Any suggested mitigations.

### Response Timeline
- **Initial Acknowledgement**: Within 48 hours of report submission.
- **Triage & Assessment**: Within 5 business days, including confirmation of severity and impact.
- **Patch Release & Disclosure**: Fixes will be developed privately and released as an advisory patch. Public disclosure will be coordinated with the reporter following patch availability.
