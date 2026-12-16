# Auto-approval policy for deepl-go

This repository adopts the global policy. It removes no allowed class and adds the deny rules
under "Additional deny rules" below.

As a review-by-risk pilot repository (`pilot/risk-intent`), Gitar rates each merge request
against `.gitar/config/risk.md`. Gitar approves a Low or Medium rating, unless an additional deny
rule below applies, and leaves a High rating for human review. `.gitar/config/merge.md` limits
auto-merge to a Low rating.

## Additional deny rules

On top of the central criteria, Gitar must **not** approve an MR when:

- The MR changes the behavior of a non-test `.go` file in the repository root and changes no
  `*_test.go` file.
- The MR adds an exported identifier or changes user-visible behavior and adds no entry under
  `## [Unreleased]` in `CHANGELOG.md`.
