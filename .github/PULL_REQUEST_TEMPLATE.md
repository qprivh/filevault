## Description
<!-- Краткое описание изменений -->

## Type of change
- [ ] feat: new feature
- [ ] fix: bug fix
- [ ] refactor: code restructuring
- [ ] test: test changes
- [ ] docs: documentation
- [ ] chore: maintenance

## How to verify
1. `go build ./...` — чисто
2. `go test ./...` — все PASS
3. `cd tests/e2e && npx playwright test` — 60/60 PASS
4. `docker-compose up -d` — сервисы стартуют

## Breaking changes
- [ ] Yes
- [ ] No

## Checklist
- [ ] Код следует принятому стилю (gofmt)
- [ ] Добавлены тесты для новой функциональности
- [ ] Обновлена документация (если необходимо)
- [ ] CHANGELOG.md обновлён
