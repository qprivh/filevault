# Contributing to FileVault

## Git Flow

This project follows [Git Flow](https://nvie.com/posts/a-successful-git-branching-model/).

### Branch structure

| Branch | Purpose | Base branch |
|--------|---------|-------------|
| `main` | Production-ready releases | — |
| `develop` | Integration branch for features | `main` |
| `feature/<name>` | New features | `develop` |
| `fix/<name>` | Bug fixes | `develop` |
| `chore/<name>` | Maintenance (deps, CI, refactoring) | `develop` |
| `docs/<name>` | Documentation-only changes | `develop` |
| `release/<version>` | Release preparation | `develop` |
| `hotfix/<name>` | Critical production fixes | `main` |

### Workflow

1. **Feature work:** branch from `develop`, merge back into `develop` via PR
2. **Bug fixes:** same as features, branch from `develop` with `fix/` prefix
3. **Release:** create `release/<version>` from `develop`, bump version, merge to `main` and `develop`
4. **Hotfix:** branch from `main` with `hotfix/` prefix, fix, merge to both `main` and `develop`

### Naming conventions

- Branch names: lowercase kebab-case, e.g. `feature/conflict-viewer`
- Commit messages: [Conventional Commits](https://www.conventionalcommits.org/)
  - Format: `<type>(<scope>): <description>`
  - Types: `feat`, `fix`, `refactor`, `test`, `docs`, `chore`
  - Example: `feat(conflicts): add side-by-side diff viewer`

## Pull Request Process

1. Create a feature/fix branch from `develop`
2. Make changes — keep commits small and focused
3. Run tests locally: `go test ./...`
4. Push and open a PR into `develop`
5. Ensure CI passes (build, lint, tests, race detection)
6. At least one reviewer must approve before merging
7. Squash-merge into `develop` with a descriptive commit message

### PR Description Template

```markdown
## What
Brief description of the change.

## Why
Motivation / context.

## How to verify
1. `go test ./...` — all green
2. `docker-compose up` — service starts
3. <manual test steps if applicable>

## Related items
- Closes #<issue>
```

## Release Procedure

1. From `develop`, create `release/<version>` branch
2. Update `CHANGELOG.md` with the new version and date
3. Update `STATUS.md` if test counts or service status changed
4. Create a signed git tag: `git tag -a v<version> -m "v<version>"`
5. Merge `release/<version>` into `main` and `develop`
6. Build Docker images (`docker-compose build` or CI). Push to registry if configured.
7. Deploy

## Running Tests

### All Go tests
```bash
go test ./...
```

### Single service
```bash
go test ./file-service/... -v
```

### Integration tests (require running dev stack)
```bash
docker-compose -f docker-compose.yml -f docker-compose.dev.yml up -d
go test ./tests/integration/...
```

### E2E (Playwright)
```bash
cd tests/playwright
npm install
npm test
```

## Project Structure

```
filevault/
├── proto/              # gRPC contracts (protobuf)
├── internal/           # Shared libraries
│   ├── audit/          # Transactional outbox client
│   ├── authz/          # Authorization checker
│   └── tls/            # TLS configuration helper
├── *-service/          # Individual microservices
├── gateway/            # HTTP → gRPC proxy
├── frontend/           # Vanilla JS UI
├── nginx/              # Reverse proxy + TLS
├── tests/              # Integration + E2E tests
└── docs/               # Schema and documentation
```

## Code Style

- Formatting: `gofmt` (enforced in CI)
- Imports: standard library first, then project packages, then third-party
- Error handling: use gRPC status codes (`codes.NotFound`, `codes.Internal`, etc.)
- Tests: use `sqlmock` for unit tests, live services for integration
