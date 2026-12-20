# Contributing to TaskFlow

## Development

1. Install Go, Bun/Node, Docker, and Make.
2. Copy `.env.example` to `.env`.
3. Start dependencies: `docker compose up -d postgres redis`
4. Run API: `make dev`

## Checks

Run before opening a PR:

```bash
make fmt
make lint
make typecheck
make test
make build
```

For full verification:

```bash
make verify
```

## Pull requests

- Use Conventional Commits.
- Add tests for behavior changes.
- Do not include secrets.
- Describe security and migration impact when relevant.
