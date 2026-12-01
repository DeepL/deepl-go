# Changelog
All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.0.1] - 2026-12-01
### Changed
- The README introduction and the package documentation say that this is the
  official DeepL client library for Go.

## [1.0.0] - 2026-11-27
### Added
- First release of the DeepL Go client library, module `github.com/DeepL/deepl-go`, Go 1.23+.
  The README lists every method and option.
- Clients: `New` (`*Client`) and `NewAdminClient` (`*AdminClient`) with the options
  `WithServerURL`, `WithHeaders`, `WithMaxRetries`, `WithTimeout`, `WithProxy`,
  `WithSendPlatformInfo`, `WithAppInfo`, `WithHTTPClient`, `WithInsecureSkipVerify`.
- Text translation: `TranslateText`, `TranslateTexts` with `TranslateTextOptions`.
- Document translation: `TranslateDocument`, or `TranslateDocumentUpload`,
  `TranslateDocumentWaitUntilDone` and `TranslateDocumentDownload`.
- Multilingual glossaries: `CreateMultilingualGlossary`, `ListMultilingualGlossaries`.
- Languages: `GetSourceLanguages`, `GetTargetLanguages`, `GetLanguagesForResource`.
- Usage: `GetUsage`. Write: `RephraseText`, `CorrectText` and their list variants.
- Style rules: `CreateStyleRule`, `GetAllStyleRules`; style profiles: `CreateStyleProfile`.
- Spoken terms: `CreateSpokenTerms`. Translation memories: `ListTranslationMemories`,
  `ImportTranslationMemoryFromFilepath`, `ExportTranslationMemoryToFilepath`.
- Admin API: developer keys (`CreateDeveloperKey`, `ListDeveloperKeys`) and usage
  analytics (`GetUsageAnalytics`).
- Retries with exponential backoff (5 by default, 1 s to 120 s, with jitter) on 429, 5xx
  and connection failures other than TLS errors; calls that create a resource retry only on
  429 or before the request was sent. Each attempt times out after 10 s by default.
- API and connection failures are a `*deepl.Error`; `errors.Is` matches it against
  `ErrAuthorization`, `ErrNotFound`, `ErrTooManyRequests`, `ErrQuotaExceeded`,
  `ErrConnection` or `ErrDocumentNotReady`, and other statuses have no kind.
  `TranslateDocument` and the translation memory file helpers wrap their failures in
  `*DocumentTranslationError` and `*TranslationMemoryJobError`. Invalid arguments return an
  `*ArgumentError` before any request is sent.

[Unreleased]: https://github.com/DeepL/deepl-go/compare/v1.0.1...HEAD
[1.0.1]: https://github.com/DeepL/deepl-go/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/DeepL/deepl-go/releases/tag/v1.0.0
