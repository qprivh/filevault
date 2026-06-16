# Contributing to FileVault

## Git Flow

We follow the [Git Flow](https://nvie.com/posts/a-successful-git-branching-model/) branching model.

### Branches

| Branch | Purpose |
|--------|---------|
| `main` | Production-ready code |
| `develop` | Integration branch for features |
| `feature/*` | New functionality |
| `bug-fix/*` | Bug fixes |
| `release/*` | Stabilization before release |
| `hotfix/*` | Urgent production fixes |

### Workflow

1. **New feature** — create a branch from `develop`:
   ```bash
   git checkout develop
   git pull origin develop
   git checkout -b feature/my-feature
   ```

2. **Bug fix** — create a branch from `develop`:
   ```bash
   git checkout develop
   git pull origin develop
   git checkout -b bug-fix/fix-description
   ```

3. **Commit** — use clear, descriptive messages:
   ```
   feat(file): add SHA-256 deduplication on upload
   fix(version): correct revert comment for version >= 10
   test(gateway): update mocks for SearchUsers RPC
   docs: add README and CONTRIBUTING
   ```

4. **Pull Request** — merge back into `develop` via PR with:
   - Clear description of changes
   - Reference to related issue/task
   - Confirmation that `go test ./...` passes

5. **Release** — when `develop` is stable, follow `RELEASE.md`:
   ```bash
   git checkout -b release/0.6.0 develop
   # verify tests, update CHANGELOG version section
   git checkout main && git merge --no-ff release/0.6.0
   git tag -a v0.6.0 -m "Release 0.6.0"
   git checkout develop && git merge --no-ff release/0.6.0
   ```

6. **Hotfix** — urgent fix from `main`:
   ```bash
   git checkout -b hotfix/critical-fix main
   # fix, then merge to main AND develop
   ```

### Rules

- **Never commit directly to `main` or `develop`**
- Always create `feature/*` for new functionality
- Always create `bug-fix/*` for fixes
- Run `go test ./...` before pushing
- Keep PRs small and focused

## Testing

```bash
# Unit tests (no infrastructure needed)
go test ./...

# Integration tests (services must be running)
docker compose up -d
go test -tags=integration ./tests/integration/...

# E2E tests
cd tests/e2e && npx playwright test
```

## Code Style

- Go: standard `gofmt`, no unnecessary comments
- Proto: one service per `.proto` file
- SQL: schema in `docs/schema.sql`, migrations in `docs/migrations/`
