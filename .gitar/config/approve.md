# Auto-approval policy for deepl-go

This repository adopts the global policy. It removes no allowed class and adds the deny rules below.

As a review-by-risk pilot repository (`P-1`), it is rated against `.gitar/config/risk.md`.

## Deny rules

Leave the merge request for human review when it:

- updates a dependency. Dependency updates change what users of the published package install,
  so they always wait for a human.
- changes `.auto-approve.yaml` or the Renovate config (`renovate.json` or `renovate.json5`).
- cuts a release: it updates the version numbers in the files that `.bumpversion.toml` lists
  (the `Version` constant in `client.go`) and moves the `[Unreleased]` section of `CHANGELOG.md`.
