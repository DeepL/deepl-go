# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Initial standalone Go module (`github.com/DeepLcom/deepl-go`) with the vendored
  DeepL contract fixtures.
- `Client` with functional options (`New`), Free/Pro endpoint auto-detection from
  the `:fx` key suffix, a redacting opaque auth key, and a default `User-Agent`
  of `deepl-go/<version> (<os>; <arch>)`.
- Error taxonomy: `ErrAuth` (403), `ErrTooManyRequests` (429), `ErrQuota` (456),
  and the `APIError`, `NetworkError`, `DecodeError`, `DocumentError`, and
  `ConfigError` types.
- Automatic retry on 429/5xx with full-jitter exponential backoff, honoring
  `Retry-After` (delay-seconds or HTTP-date); non-idempotent calls are excluded.
- `TranslateText` with the full option set (source/target language, context,
  formality, model type, sentence splitting, formatting, tag handling and
  version, single/multiple glossaries, style ID, translation memory, custom
  instructions, and billed-character reporting).
- Read endpoints: `GetSourceLanguages`, `GetTargetLanguages`, `GetUsage`
  (grouped usage subtypes with a derived `LimitReached`/`AnyLimitReached`), and
  `GetGlossaryLanguagePairs`.
- Document translation: `UploadDocument` (streamed multipart, never retried,
  size-capped, with multipart-filename validation), `GetDocumentStatus`,
  `DownloadDocument` (streamed, retried) and `DownloadDocumentToFile` (temp file
  + atomic rename), and the `TranslateDocumentFromFile` convenience that polls
  with a sleep-budget and wall-clock deadline and surfaces a `DocumentError`
  carrying the handle on a post-billing download failure.
- Multilingual (v3) glossary management: `CreateGlossary` (not retried),
  `ListGlossaries`, `GetGlossary`, `RenameGlossary`, `DeleteGlossary`,
  `GetGlossaryEntries`, `ReplaceGlossaryDictionary`, and
  `DeleteGlossaryDictionary`.
- `RephraseText` (write/rephrase) with `WithRephraseTargetLang`,
  `WithWritingStyle`, and `WithTone`; writing style and tone are mutually
  exclusive (a `ConfigError` when both are set).
- Style rule lists (v3): `CreateStyleRule` (not retried), `ListStyleRules`,
  `GetStyleRule`, `RenameStyleRule`, `DeleteStyleRule`, `ReplaceConfiguredRules`,
  and custom-instruction CRUD (`AddCustomInstruction` (not retried),
  `GetCustomInstruction`, `ReplaceCustomInstruction`, `DeleteCustomInstruction`).
- `ListTranslationMemories`.
