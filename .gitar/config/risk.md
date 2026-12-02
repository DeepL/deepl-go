## Jira projects

- AX

## 1. Risk assessment

### High risk

An MR is **High** risk when it does any of the following:

- Breaks the public API of the module `github.com/DeepL/deepl-go` (package `deepl`, the non-test
  `.go` files in the repository root): it removes or renames an exported type, function, method,
  field, constant, option (`With*`) or error (`ErrAuthorization`, `*Error`, `*ArgumentError` and
  the others in `errors.go`), changes a signature, field type or default value, or changes the
  behavior of an existing exported function.
- Raises the minimum supported Go version (the `go` directive in `go.mod`), or changes the Go
  version of the `msrv_*` or `min-toolchain` jobs.
- Changes the module path in `go.mod`, or adds, removes or updates a dependency in `go.mod`. It
  changes what users of the module install.
- Changes how the library builds and sends requests: server URL selection and the Free/Pro
  endpoint detection (`freeServerURL`, `proServerURL`, `IsFreeAccountAuthKey`, `New` in
  `client.go`), the `Authorization` or `User-Agent` header (`auth.go`, `setHeaders` in
  `transport.go`), retries and backoff (`retry.go`, `executeWith` in `transport.go`), timeouts,
  proxy or TLS handling (`buildHTTPClient` in `client.go`, `transport.go`).
- Changes input checks or redaction: `validateMultipartFilename`, `checkStorageURL`, `stripURL`,
  or the `String`/`GoString` methods of `authKey`.
- Cuts a release or changes how one is cut or published: it updates the `Version` constant in
  `client.go`, moves the `[Unreleased]` section of `CHANGELOG.md`, or changes `.releaserc.mjs`,
  `.bumpversion.toml` or `.github/workflows/release.yml`.
- Changes `.auto-approve.yaml` or the Renovate config (`renovate.json` or `renovate.json5`).
  They decide which merge requests bots approve or merge without a review.
- Changes `ci/clean-repo-lint.sh`, or adds an internal URL, internal hostname, team chat
  channel or person's name to any tracked file. The repository is mirrored to public GitHub.

### Medium risk

An MR is **Medium** risk when it does any of the following and nothing in the High list:

- Changes logic in a non-test `.go` file in the repository root, or in `examples/**`.
- Removes a test case or weakens an assertion in a `*_test.go` file.
- Removes, skips or weakens a check job in `.gitlab-ci.yml` or `.github/workflows/ci.yml`, or
  changes CI configuration (`.gitlab-ci.yml`, `.github/workflows/**`, `.golangci.yml`) in
  another way.
- Changes more than 10 non-test `.go` files or 400 lines outside tests and documentation.

## 2. Auto-approval criteria

On top of the central criteria, Gitar must **not** approve an MR when:

- The MR changes the behavior of a non-test `.go` file in the repository root and changes no
  `*_test.go` file.
- The MR adds an exported identifier or changes user-visible behavior and adds no entry under
  `## [Unreleased]` in `CHANGELOG.md`.

## 3. Auto-apply criteria

Gitar must **not** apply changes on its own when:

- The change touches an exported identifier or `go.mod`.
- The change alters behavior: logic, defaults, retries, timeouts or error handling.
- The change touches the `Version` constant in `client.go`, `.bumpversion.toml`, or a released
  section of `CHANGELOG.md` (any section below `## [Unreleased]`).
