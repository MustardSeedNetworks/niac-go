# Security Policy

## Supported versions

Until NIAC reaches 1.0, only the **latest released version** receives
security fixes. Older 0.x versions are kept on the repo for reference but
are not patched — upgrade to the current minor.

| Version | Supported |
| ---------------- | ------------------- |
| Latest (`main`) | :white_check_mark: |
| Older 0.x | :x: |
| Future 1.x | :white_check_mark: |

## Reporting a vulnerability

**Please do not open a public issue for a security vulnerability.**

Use one of these private channels:

1. **GitHub Security Advisories (preferred):**
   <https://github.com/MustardSeedNetworks/niac-go/security/advisories/new>.
   Creates a private advisory visible only to maintainers and you, with
   a built-in audit trail and CVE coordination workflow.
2. **Email:** `kris.armstrong@icloud.com` with subject
   `[NIAC SECURITY]`.

Include in your report:

- A description of the vulnerability and the affected component(s).
- Steps to reproduce, ideally with a minimal proof-of-concept.
- The version / commit you tested against.
- The potential impact (e.g. unauthenticated RCE, info disclosure, DoS).
- A suggested fix or mitigation, if you have one.

## What to expect

- **Acknowledgment** within 2 business days.
- **Triage** with a severity assessment within 7 business days.
- **Fix or mitigation** released within the target window for the
  severity tier (see table below). We coordinate disclosure timing
  with you for high-impact issues.
- **Credit** in the resulting GitHub Security Advisory and release
  notes, if you'd like it.

### Severity levels

| Level | Description | Target Resolution |
| -------- | ----------------------------------- | ----------------- |
| Critical | Remote code execution, auth bypass | 24-48 hours |
| High | Data exposure, privilege escalation | 7 days |
| Medium | Limited impact vulnerabilities | 30 days |
| Low | Minor issues, hardening | Next release |

## Scope

In scope:

- Code in this repository (Go backend, embedded React UI, CI workflows,
  release pipeline).
- Built artifacts published as part of a tagged GitHub release
  (verifiable via the included `cosign` signatures and SBOM).

Out of scope:

- Vulnerabilities in third-party dependencies — please report those
  upstream. We track them via Dependabot and `govulncheck` and patch
  on the next release.
- Denial of service requiring sustained external traffic.
- Social engineering or physical access attacks.
- Self-inflicted misconfigurations (e.g. publishing the setup-code or
  CLI-credential files, or exposing the daemon to a public network).

## Hardening notes for operators

- There is no default credential and no unauthenticated mode. A new
  daemon is claimed with a one-time setup code read from its data
  directory; see "Signing in" in docs/DEPLOYMENT.md.
- Give automation its own API token with the narrowest scope it needs.
- A loopback daemon refuses requests whose `Host` header is not its own
  loopback address (DNS-rebinding guard).
- Set `--webhook-allowed-host` to lock the alert webhook destination
  to a known host (the default rejects raw private/loopback IPs but an
  explicit allowlist is the canonical SSRF defense).
- Verify release artifacts with `cosign verify-blob` against
  `<file>.cosign.bundle`. Each release also ships a CycloneDX SBOM per
  archive — the verification recipe is in the GitHub release notes.

## Acknowledgments

We appreciate security researchers who help keep NIAC secure.
Contributors are credited in the resulting GitHub Security Advisory /
release notes unless they prefer to remain anonymous.
