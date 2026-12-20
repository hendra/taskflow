# Security Policy

## Reporting a vulnerability

Please use GitHub private vulnerability reporting for this repository when available.
If private reporting is not available, open a security advisory draft or contact the maintainer through GitHub.

Do not open public issues for unpatched vulnerabilities.

## Supported versions

| Version | Supported |
| --- | --- |
| v0.1.x | Yes |

## Security notes

- TaskFlow uses Argon2id for password hashing.
- API keys and worker credentials are stored hashed (SHA-256) and shown only once.
- Job payloads are treated as untrusted input and are never executed as code.
- Workers must use scoped credentials and valid leases/fencing tokens.
- See `docs/security/threat-model.md` for the threat model.
