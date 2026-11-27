# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- First release of the DeepL Go client library, module `github.com/DeepL/deepl-go`, Go 1.23+.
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
- Failures are a `*deepl.Error` matching `ErrAuthorization`, `ErrNotFound`,
  `ErrTooManyRequests`, `ErrQuotaExceeded`, `ErrConnection` or `ErrDocumentNotReady` with
  `errors.Is`; invalid arguments return an `*ArgumentError` before any request is sent.
