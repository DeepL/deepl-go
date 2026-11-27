# Contributing

Thanks for your interest in contributing! This document follows the same
contribution model as DeepL's other SDKs.

## Code of Conduct

This project follows the DeepL open-source Code of Conduct. Report unacceptable
behavior to open-source@deepl.com.

## Issues

When reporting a problem, include enough context to reproduce it: the module
version, your Go version, a minimal example, and the actual vs expected behavior.

## Pull requests

Before opening a PR with code or documentation changes, open an issue describing
the proposed change first, so effort isn't duplicated and the team can confirm
it's something we'd accept.

## Development

```bash
go build ./...
go test ./...                       # offline; real-API tests run when DEEPL_AUTH_KEY is set
gofmt -l .                          # must print nothing
go vet ./...
golangci-lint run
```

Practices for this repo:

- **TDD** — write a failing test first, then the minimal code to pass it, then
  refactor. Group tests with the logic they cover.
- **Tests** — in-process `httptest` stub tests are the required, offline CI
  gate; real-API tests (`TestLive*`, gated on `DEEPL_AUTH_KEY`, the admin ones
  on `DEEPL_ADMIN_KEY`, optionally `DEEPL_SERVER_URL`) validate against the
  real API.
- **Commits** — [Conventional Commits](https://www.conventionalcommits.org/),
  one logical change per commit.
- **Versioning** — [Semantic Versioning](https://semver.org/). `v0.x` while
  experimental; breaking changes are allowed pre-1.0.
- **Changelog** — every user-facing change gets a [Keep a
  Changelog](https://keepachangelog.com/) entry under `[Unreleased]`, using only
  the standard categories (Added/Changed/Deprecated/Removed/Fixed/Security).
- **Docs** — exported identifiers carry doc comments; behavior is verified
  against the official [OpenAPI spec](https://github.com/DeepLcom/openapi).

## Licensing

By contributing you agree that your contributions are licensed under the
project's [MIT License](LICENSE).
