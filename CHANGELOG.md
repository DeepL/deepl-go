# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Initial standalone Go module (`github.com/DeepLcom/deepl-go`).
- `Client` with functional options (`New`): `WithServerURL`, `WithHeaders`,
  `WithMaxRetries`, `WithTimeout`, `WithProxy`, `WithSendPlatformInfo`,
  `WithAppInfo`, `WithHTTPClient` and `WithInsecureSkipVerify`. Free/Pro server
  auto-detection from the `:fx` key suffix (`IsFreeAccountAuthKey`), a trimmed
  and redacted auth key, and the User-Agent
  `deepl-go/<version> (<os>) go/<go version> [<appName>/<appVersion>]`.
- `New` returns an `*ArgumentError` for an empty auth key, a server or proxy URL
  that is not an absolute `http`/`https` URL with a host, and invalid option
  values.
- Errors: `*Error` (`Message` from the API's `message`/`detail`,
  `HTTPStatusCode`, `ShouldRetry`) matching the sentinels `ErrAuthorization`
  (401, 403), `ErrNotFound` (404), `ErrTooManyRequests` (429 after retries),
  `ErrQuotaExceeded` (456) and `ErrConnection` (no HTTP response);
  `*ArgumentError` for invalid arguments. A cancelled caller `ctx` is returned
  as `ctx.Err()`.
- Retries on 429, 5xx and network failures (5 retries by default), with backoff
  starting at 1 s, ×1.6 per retry up to 120 s, ±23 % jitter. TLS errors and a
  proxy's error answer to `CONNECT` are not retried. Calls that create a
  resource (document upload, glossary, style rule and custom instruction
  creation) retry only on 429 and on failures before the request was sent.
- Per-attempt timeout of 10 s by default, never shorter than the time until the
  next retry and not covering a streamed download's body.
- Resource ids are escaped in URL paths, and query strings encode a space as
  `%20`.
- `Ptr` helper for optional `*bool` and `*int` fields.
- `TranslateText` with the full option set (source/target language, context,
  formality, model type, sentence splitting, formatting, tag handling and
  version, single/multiple glossaries, style ID, translation memory, custom
  instructions, and billed-character reporting).
- Read endpoints: `GetSourceLanguages`, `GetTargetLanguages`, `GetUsage`
  (grouped usage subtypes with a derived `LimitReached`/`AnyLimitReached`), and
  `GetGlossaryLanguagePairs`.
- Multilingual (v3) glossary management: `CreateGlossary`, `ListGlossaries`,
  `GetGlossary`, `RenameGlossary`, `DeleteGlossary`, `GetGlossaryEntries`,
  `ReplaceGlossaryDictionary`, and `DeleteGlossaryDictionary`.
- `RephraseText` (write/rephrase) with `WithRephraseTargetLang`,
  `WithWritingStyle`, and `WithTone`; writing style and tone are mutually
  exclusive (an `ArgumentError` when both are set).
- Style rule lists (v3): `CreateStyleRule`, `ListStyleRules`, `GetStyleRule`,
  `RenameStyleRule`, `DeleteStyleRule`, `ReplaceConfiguredRules`, and
  custom-instruction CRUD (`AddCustomInstruction`, `GetCustomInstruction`,
  `ReplaceCustomInstruction`, `DeleteCustomInstruction`).
- `ListTranslationMemories`.
- `TranslateTexts` translates a list of texts; `TranslateText` now takes and
  returns a single text.
- `TranslateTextOptions` fields `StyleProfile` (a style profile, sent as
  `style_profile_id`) and `ExtraBodyParameters` (added to the request body
  last).
- Resource references: `MultilingualGlossaryRef`, `StyleRuleRef`,
  `StyleProfileRef` and `TranslationMemoryRef`, satisfied by the id types
  `GlossaryID`, `StyleRuleID`, `StyleProfileID` and `TranslationMemoryID` and by
  `Glossary`, `StyleRule` and `TranslationMemory`.
- `TranslateText` and `TranslateTexts` return an `*ArgumentError` without
  sending a request for an empty text or target language, `Glossary` together
  with `GlossaryIDs`, more than five `GlossaryIDs`, or a
  `TranslationMemoryThreshold` without `TranslationMemory` or outside 0..100.
- Document translation: `TranslateDocument` (upload, wait, download),
  `TranslateDocumentUpload` and `TranslateDocumentUploadFromReader`,
  `TranslateDocumentGetStatus`, `TranslateDocumentWaitUntilDone` and
  `TranslateDocumentDownload` and `TranslateDocumentDownloadToWriter`, with
  `TranslateDocumentOptions` (formality, glossaries, style rule, style profile,
  translation memory and threshold, `OutputFormat`, `EnableWatermark`,
  `Filename`, `Timeout`, `ExtraBodyParameters`) and `WaitOptions`.
- `DocumentStatus.DocumentID` and the methods `OK()` and `Done()`.
- `ErrDocumentNotReady` for a 503 on a document download, and
  `*DocumentTranslationError` (with `Handle`, `HTTPStatusCode`, `ShouldRetry`)
  for any failure of `TranslateDocument`.
- Document uploads return an `*ArgumentError` without sending a request for a
  missing input file, an empty target language, `Glossary` together with
  `GlossaryIDs`, more than five `GlossaryIDs`, a glossary without a source
  language, or a `TranslationMemoryThreshold` without `TranslationMemory` or
  outside 0..100.

### Changed

- **Breaking:** document waits poll every 5 s and stop only at
  `WaitOptions.Timeout` (or `TranslateDocumentOptions.Timeout`); without it they
  wait without limit. The fixed poll budget, the 10-minute limit and the
  `seconds_remaining`-based interval are gone.
- **Breaking:** `TranslateDocument` and `TranslateDocumentDownload` fail before
  any request when the output path exists, instead of replacing it.
- **Breaking:** `DocumentStatus.SecondsRemaining` is an `*int` and
  `BilledCharacters` an `*int64` (were `*uint64`).
- The per-attempt timeout restarts with every chunk of a request body being
  sent, so it no longer cuts a slow document upload.
- A document download whose body is cut off is requested again within the
  retry budget; `TranslateDocumentDownloadToWriter` only while nothing has been
  written to the writer.
- Upload file names may contain `"` and `\`; only CR, LF and NUL are rejected.
- **Breaking:** `TranslateText(ctx, text, sourceLang, targetLang, opts)` and
  `TranslateTexts(ctx, texts, sourceLang, targetLang, opts)` take the source
  language as a positional argument (`""` to auto-detect) and options as a
  `*TranslateTextOptions` struct (`nil` for none) instead of functional options.
- **Breaking:** the glossary, style rule and translation memory options are
  `Glossary`, `GlossaryIDs`, `StyleRule` and `TranslationMemory`, and accept an
  id or the resource object. `TranslationMemoryThreshold` is an `*int`.
- **Breaking:** `show_billed_characters` is always sent, and
  `TextResult.BilledCharacters` is an `int64` (was `*uint64`).
- **Breaking:** `TagHandling` is renamed `TagHandlingMode`
  (`TagHandlingModeHTML`, `TagHandlingModeXML`), and `SplitSentences` is renamed
  `SentenceSplittingMode` (`SentenceSplittingModeAll`,
  `SentenceSplittingModeOff`, `SentenceSplittingModeNoNewlines`).

- Response enums are open: `ModelType`, `TagHandlingVersion`, `EntriesFormat`
  and `DocumentStatusCode` (renamed from `DocStatus`) keep unknown API values
  instead of failing the call. Constants follow the type name
  (`ModelTypeQualityOptimized`, `TagHandlingVersionV2`,
  `DocumentStatusCodeDone`).
- Real-API tests read `DEEPL_AUTH_KEY` (was `DEEPL_API_KEY`); so do the examples.

### Removed

- `WithBaseURL` (now `WithServerURL`), `WithUserAgent` (set `User-Agent` with
  `WithHeaders`), and the rule that rejected plain `http` server URLs to
  non-loopback hosts.
- `ErrAuth`, `ErrQuota`, `APIError`, `NetworkError`, `DecodeError` and
  `ConfigError`, replaced by `*Error`, its sentinels and `*ArgumentError`.
- Honouring `Retry-After`, and the stderr warning of `WithInsecureSkipVerify`.
- The vendored contract fixture suite.
- `TranslateOption` and its `With*` functions (`WithSourceLang`,
  `WithGlossaryID`, `WithStyleID`, `WithTranslationMemoryID`,
  `WithShowBilledCharacters`, …); use `TranslateTextOptions`.
- `UploadDocument`, `DocumentUpload`, `GetDocumentStatus`, `DownloadDocument`,
  `DownloadDocumentToFile` and `TranslateDocumentFromFile`, replaced by the
  `TranslateDocument*` methods; `DocumentOption`, `WithDocumentSourceLang` and
  `WithDocumentFormality`, replaced by `TranslateDocumentOptions`; and
  `DocumentError`, replaced by `*DocumentTranslationError` and `*Error`.
