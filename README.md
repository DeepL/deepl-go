# DeepL Go Library

[![Go Reference](https://pkg.go.dev/badge/github.com/DeepL/deepl-go/v2.svg)](https://pkg.go.dev/github.com/DeepL/deepl-go/v2)
[![License: MIT](https://img.shields.io/badge/license-MIT-blueviolet.svg)](https://github.com/DeepL/deepl-go/blob/main/LICENSE)

The official Go client library for the DeepL API.

The [DeepL API][api-docs] is a language AI API that allows other computer programs
to send texts and documents to DeepL's servers and receive high-quality
translations and improvements to the text. This opens a whole universe of
opportunities for developers: any translation product you can imagine can now
be built on top of DeepL's best-in-class translation technology.

The DeepL Go library offers a convenient way for applications written in
Go to interact with the DeepL API. We intend to support all API functions
with the library except those listed as out of scope below, though support for
new features may be added to the library after they're added to the API.

## Features

- **Text translation** with the full option set: formality, glossaries,
  context, model selection, and tag handling
- **Document translation**: one call, or upload, status, wait and a streamed download
- **Multilingual glossaries** (v3)
- **Write** (rephrase and correct), style rules with custom instructions, style
  profiles, spoken terms, translation memories (management, segments,
  import and export of TMX files), and example documents
- **Languages and usage** lookup
- **Admin API**: developer keys and usage analytics (`AdminClient`)
- **Free/Pro endpoint auto-detection**, automatic retries with exponential
  backoff, typed errors, per-request options, and `context.Context` support throughout
- **Zero third-party dependencies**: only the Go standard library

Realtime voice and the legacy glossary v2 API are out of scope.

## Getting an authentication key

To use this library you need a DeepL API authentication key. To get one, [create
a DeepL account][pro-account]. With a Free account you can translate up to
500,000 characters per month for free. Free API keys carry a `:fx` suffix; the
client auto-detects whether to use the Free (`api-free.deepl.com`) or Pro
(`api.deepl.com`) endpoint from the key.

## Installation

```bash
go get github.com/DeepL/deepl-go/v2
```

```go
import deepl "github.com/DeepL/deepl-go/v2"
```

Minimum supported Go version: **1.23**.

If you are upgrading from version 1.x, see [Migrating from v1](#migrating-from-v1)
for the breaking changes and how to adapt your code.

## Usage

### Quick start

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	deepl "github.com/DeepL/deepl-go/v2"
)

func main() {
	client, err := deepl.New(os.Getenv("DEEPL_AUTH_KEY")) // a ":fx" key selects the Free endpoint
	if err != nil {
		log.Fatal(err)
	}

	result, err := client.TranslateText(context.Background(), "Hello, world!", "DE", nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.Text)               // "Hallo, Welt!"
	fmt.Println(result.DetectedSourceLang) // "EN"
	fmt.Println(result.BilledCharacters)   // 13
}
```

The other snippets in this README assume a `ctx` (`context.Context`) and a
`client` (`*deepl.Client`) in scope. A `Client` is safe for concurrent use:
create one and share it.

### Conventions

- Every network method takes a `context.Context` first and returns an error,
  with a typed value where the call has a result.
- Required values are positional. Optional values are fields of a per-method
  options struct, passed as a trailing pointer: `nil` for none. Unset fields are
  not sent: empty strings, zero numbers, `false`, `nil` slices and `nil`
  pointers. A field is a pointer only where zero or `false` is a valid value of
  its own; `deepl.Ptr` makes one: `deepl.Ptr(true)`, `deepl.Ptr(80)`,
  `deepl.Ptr("")`.
- Every network method ends in `...deepl.RequestOption` for settings of one call,
  see [Per-request options](#per-request-options).
- Resources are referred to by typed ids (`deepl.GlossaryID`, `deepl.StyleRuleID`,
  …), which the resource's own `ID` field holds, so `client.GetGlossary(ctx, glossary.ID)`.
- Enum types (`deepl.Formality`, `deepl.ModelType`, …) are named strings. Any
  other value is sent as given, and unknown values in responses are kept.
- Methods that take one text or a list come in pairs: `TranslateText` and
  `TranslateTexts`, `RephraseText` and `RephraseTexts`, `CorrectText` and
  `CorrectTexts`. The list variants return one result per text, in order.
- Result fields are plain values. A zero value means "absent" (an empty string, a
  zero `time.Time`: check `IsZero`). A pointer is used only where zero is a valid
  value of its own, such as `Usage.Character` or a developer key's usage limits.
- The `json` tags of the response models describe the SDK's own form, for
  caching; a value survives `json.Marshal` and `json.Unmarshal` unchanged. Do not
  unmarshal raw API responses into them, and do not log the JSON form: it holds
  secrets such as `DocumentHandle.Key` and the pre-signed
  `TranslationMemoryJob.DownloadURL`.
- Invalid arguments (an empty id, name or text, an id of `.` or `..`, conflicting
  options, an invalid header, …) are an `*deepl.ArgumentError` returned before
  any request is sent.
- A `Client` is created with `New`; a zero `Client` (or `AdminClient`) is not
  usable.

### Translating text

`TranslateText` translates one text and returns a `TextResult`; `TranslateTexts`
takes a `[]string` and returns a `[]TextResult` in the same order. Both take the
target language and an optional `*deepl.TranslateTextOptions` (`nil` for none):

```go
results, err := client.TranslateTexts(ctx, []string{"Hello", "World"}, "DE",
	&deepl.TranslateTextOptions{
		SourceLang:         "EN", // "" lets DeepL detect it
		Formality:          deepl.FormalityMore,
		PreserveFormatting: deepl.Ptr(true),
		Customizations: &deepl.TranslationCustomizations{
			GlossaryIDs: []deepl.GlossaryID{"a74d88fb-…"},
		},
	})
if err != nil {
	log.Fatal(err)
}
fmt.Println(results[0].Text, results[1].Text)
```

Each `TextResult` has `Text`, `DetectedSourceLang`, `BilledCharacters` (always
set), `ModelTypeUsed` and `TagHandlingVersion` (empty when the request set no
model type or tag handling), and `Customizations` (`*TextResultCustomizations`,
`nil` when the response has none; the API returns it when the request sets
`ShowTranslationMemoryMatches`, when a request with several translation memories
left one out or could not search all of them, or when it sets `OnNoMatch` with a
glossary). `Customizations` reports `GlossaryIDs` (the
glossaries applied to this text, returned when the request sets `OnNoMatch` with
a glossary: `nil` when not reported, empty when every glossary was skipped),
`SkippedTranslationMemories` (each with `TranslationMemoryID` and `Reason`, such
as `"not_found"` or `"language_pair_not_supported"`),
`TranslationMemorySearchCapped` and `TranslationMemoryMatches` (the translation
memory segments integrated into the text, returned when the request sets
`ShowTranslationMemoryMatches`: `nil` when not reported, empty when nothing from
the translation memory reached the output). Each `TranslationMemoryMatch` has
`TranslationMemoryID`, `SegmentID`, `MatchScore` (a `float64`, up to 100) and
`TextRanges` (`[]deepl.TextRange`, `nil` with `TagHandling`): half-open
`Start`/`End` offsets in `Text` that count Unicode code points, not bytes, so
index `[]rune(result.Text)` with them.

`TranslateTextOptions` fields:

- `SourceLang`: the language of the text; `""` auto-detects.
- `Customizations` (`*deepl.TranslationCustomizations`): all customizations in
  one object, sent as `customizations`. `nil` is not sent; an empty struct is
  sent as `{}`. Its fields, each sent only when set (a non-nil empty slice is
  sent as `[]`):
  - `GlossaryIDs`: glossaries (`[]deepl.GlossaryID`), applied in order.
  - `StyleRuleID`: a style rule list (`deepl.StyleRuleID`).
  - `CustomInstructions`: instructions (`[]string`) that customize the
    translation.
  - `TranslationMemories`: translation memories
    (`[]deepl.TranslationMemoryCustomization`, each a `TranslationMemoryID` and
    an optional `Threshold`, `deepl.Ptr(80)`).
  - `ExampleDocumentIDs`: example documents (`[]deepl.ExampleDocumentID`).
  - `OnNoMatch`: what happens when a glossary has no dictionary for the
    language pair: `deepl.OnNoMatchFail` (the API default) or `OnNoMatchSkip`.

  Limits and values inside `Customizations` are checked by the API.
- `StyleProfileID`: a style profile (`deepl.StyleProfileID`). Not together with
  `Customizations`.
- `ShowTranslationMemoryMatches` (`bool`): report the translation memory
  segments used in `TextResultCustomizations.TranslationMemoryMatches`. Sent
  only when `true`. The request needs a translation memory
  (`Customizations.TranslationMemories`, `TranslationMemoryID` or one linked
  through `StyleProfileID`); without one the API returns an error. Can be
  combined with `Customizations` and `StyleProfileID`.
- Deprecated, use `Customizations` instead; each is an `*ArgumentError` together
  with `Customizations`:
  - `GlossaryID`: a glossary (`deepl.GlossaryID("…")`, or a `Glossary`'s `ID`).
  - `GlossaryIDs`: up to five glossaries. Not together with `GlossaryID`.
  - `StyleRuleID`: a style rule list (`deepl.StyleRuleID`).
  - `TranslationMemoryID`: a translation memory (`deepl.TranslationMemoryID`).
  - `TranslationMemoryThreshold`: minimum match percentage, 0 to 100
    (`deepl.Ptr(80)`). Requires `TranslationMemoryID`.
  - `CustomInstructions`: instructions (`[]string`) that customize the
    translation.
- `Formality`: `deepl.FormalityLess`, `FormalityMore`, `FormalityPreferLess`,
  `FormalityPreferMore` or `FormalityDefault`.
- `SplitSentences`: `deepl.SentenceSplittingModeAll`, `SentenceSplittingModeOff`
  or `SentenceSplittingModeNoNewlines`.
- `PreserveFormatting`, `OutlineDetection`: `*bool`.
- `Context`: text that influences the translation but is not translated or billed.
- `TagHandling`: `deepl.TagHandlingModeHTML` or `TagHandlingModeXML`.
- `TagHandlingVersion`: `deepl.TagHandlingVersionV1` or `TagHandlingVersionV2`.
- `SplittingTags`, `NonSplittingTags`, `IgnoreTags`: XML tag names.
- `ModelType`: `deepl.ModelTypeQualityOptimized` or
  `ModelTypeLatencyOptimized` (`ModelTypePreferQualityOptimized` is a legacy
  alias of the first).

An empty text or target language, an empty text list, `GlossaryID` together with
`GlossaryIDs`, more than five `GlossaryIDs`, a `TranslationMemoryThreshold`
without `TranslationMemoryID` or outside 0..100, or `Customizations` together
with `GlossaryID`, `GlossaryIDs`, `StyleRuleID`, `StyleProfileID`,
`TranslationMemoryID`, `TranslationMemoryThreshold` or `CustomInstructions` (a
non-nil empty slice counts as set) is an `*ArgumentError`.
`billed_characters` is always requested. A response with fewer or more results
than texts sent is an `*Error`.

### Document translation

`TranslateDocument` uploads the document read from an `io.Reader`, waits until it
is translated and streams the result to an `io.Writer`. `TranslateDocumentFile`
does the same between two paths; the output path must not exist yet. DeepL infers
the format from the file name's extension.

```go
status, err := client.TranslateDocumentFile(ctx, "input.docx", "output.docx", "DE",
	&deepl.TranslateDocumentOptions{SourceLang: "EN", Formality: deepl.FormalityMore})
if err != nil {
	log.Fatal(err)
}
fmt.Println("billed characters:", status.BilledCharacters)
```

With readers and writers:

```go
in, err := os.Open("input.docx")
if err != nil {
	log.Fatal(err)
}
defer in.Close()
out, err := os.Create("output.docx")
if err != nil {
	log.Fatal(err)
}
defer out.Close()

status, err := client.TranslateDocument(ctx, in, "input.docx", out, "DE", nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println("billed characters:", status.BilledCharacters)
```

The deadline of `ctx` bounds the whole call, so set one for large documents:

```go
ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
defer cancel()
_, err := client.TranslateDocumentFile(ctx, "input.docx", "output.docx", "DE", nil)
var docErr *deepl.DocumentTranslationError
if errors.As(err, &docErr) {
	// The document was uploaded (and billed): wait for and download it without
	// uploading again, with a fresh context if ctx has expired.
	ctx, cancel = context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if _, err = client.WaitForDocument(ctx, docErr.Handle); err == nil {
		err = client.DownloadDocumentFile(ctx, docErr.Handle, "output.docx")
	}
}
if err != nil {
	log.Fatal(err)
}
```

Or run the steps yourself:

```go
handle, err := client.UploadDocumentFile(ctx, "input.docx", "DE", nil)
if err != nil {
	log.Fatal(err)
}
status, err := client.GetDocumentStatus(ctx, handle)
if err != nil {
	log.Fatal(err)
}
fmt.Println(status.Status, status.TimeRemaining)
if _, err := client.WaitForDocument(ctx, handle); err != nil {
	log.Fatal(err)
}
if err := client.DownloadDocumentFile(ctx, handle, "output.docx"); err != nil {
	log.Fatal(err)
}
```

- **`TranslateDocument`, `TranslateDocumentFile`**: an invalid argument (a nil
  reader or writer, an empty file name or target language, invalid options) is an
  `*ArgumentError`, and an input file that cannot be opened or an output path
  that exists is a `*fs.PathError`, both before any request. Once the upload
  succeeded, every failure, a cancelled or expired `ctx` included, is a
  `*deepl.DocumentTranslationError`. Its `Handle` identifies the uploaded
  document, `errors.Is` and `errors.As` reach the cause, and the last status
  read is returned with the error. `TranslateDocumentFile` removes the output
  file on failure; after a failure `TranslateDocument` may have written part of
  the result to the writer.
- **`UploadDocument`, `UploadDocumentFile`**: return a `DocumentHandle` (`ID`, a
  `DocumentID`, and `Key`; `fmt` and `log/slog` output hide the key). `UploadDocumentFile` sends the path's base
  name. The document is buffered in memory so the request can be retried, and
  one larger than 100 MiB, the largest size the API accepts, is an
  `*ArgumentError`. The upload is never billed twice (see
  [Retries and timeouts](#retries-and-timeouts)).
- **`GetDocumentStatus`**: a `DocumentStatus` with `ID`, `Status`,
  `TimeRemaining` (a `time.Duration`, an estimate, 0 when absent),
  `BilledCharacters` and `ErrorMessage`; `OK()` is false once
  the translation failed, `Done()` true once it succeeded. `Status` is a
  `DocumentStatusCode`: `DocumentStatusCodeQueued`, `…Translating`, `…Done`,
  `…Error`, or any other value the API returns.
- **`WaitForDocument`**: polls every 5 s until the translation is done. Only
  `ctx` bounds the wait. A failed translation is an `*Error` matching
  `ErrDocumentTranslationFailed` with the API's error message; the last status
  is returned with it. Unknown statuses keep polling.
- **`DownloadDocumentFile`**: writes to a path that must not exist (a
  `*fs.PathError` otherwise, before any request). `DownloadDocument` streams to
  an `io.Writer`. A translation that is not done yet is an `*Error` matching
  `ErrDocumentNotReady`. A body cut off mid-download is requested again within
  the retry budget; the writer variant does so only while nothing has been
  written to the writer.

`TranslateDocumentOptions` (also taken by the upload methods):

- `SourceLang`, `Formality`, `OutputFormat` (file extension, e.g. `"pdf"`) and
  `EnableWatermark` (`*bool`).
- `GlossaryID` or up to five `GlossaryIDs` (both need `SourceLang`),
  `StyleRuleID`, `StyleProfileID` and `TranslationMemoryID`, as in
  `TranslateTextOptions`.
- `TranslationMemoryIDs`: up to five translation memories
  (`[]deepl.TranslationMemoryID`), sent as one comma-separated field. Each
  segment is compared against all of them and the best match applies; the
  order sets no priority. The API leaves out translation memories it cannot
  use, without an error.
- `TranslationMemoryThreshold`: minimum match percentage, 0 to 100
  (`deepl.Ptr(80)`), applied to every translation memory used. Needs
  `TranslationMemoryID` or a non-empty `TranslationMemoryIDs`.
- `CustomInstructions`: up to ten instructions (`[]string`) of at most 300
  characters each that customize the translation, sent as a JSON array.

An empty `TranslationMemoryIDs` or `CustomInstructions` is not sent. The API,
not the SDK, checks their limits and rejects `TranslationMemoryIDs` together
with `TranslationMemoryID`, and either of them together with `StyleProfileID`.

### Glossaries

Glossaries are multilingual (v3): one glossary holds a dictionary per language
pair. Every method that takes a glossary takes its `deepl.GlossaryID`.

```go
glossary, err := client.CreateGlossary(ctx, "My Glossary",
	[]deepl.GlossaryDictionaryEntries{{
		SourceLang: "en",
		TargetLang: "de",
		Entries:    deepl.GlossaryEntries{"Hello": "Guten Tag"},
	}}, nil)
if err != nil {
	log.Fatal(err)
}

pair := deepl.LanguagePair{SourceLang: "en", TargetLang: "de"}
dict, err := client.GetGlossaryDictionaryEntries(ctx, glossary.ID, pair)
if err != nil {
	log.Fatal(err)
}
fmt.Println(dict.Entries["Hello"]) // "Guten Tag"

if err := client.DeleteGlossary(ctx, glossary.ID); err != nil {
	log.Fatal(err)
}
```

`GlossaryEntries` is a `map[string]string` from source to target term. Entries
are sent as TSV: `ToTSV()` trims each term and returns an `*ArgumentError` for a
term that is empty after trimming or contains a control character (C0, C1,
U+2028, U+2029); `GlossaryEntriesFromTSV` parses TSV (one `source<TAB>target`
pair per line). Every method checks the entries before sending a request.

A `GlossaryDictionaryEntries` carries either `Entries` or `CSV` (source term,
target term per row, sent as given); setting neither or both is an
`*ArgumentError`. `GetGlossaryDictionaryEntries` always returns `Entries`.

Methods:

- `CreateGlossary(ctx, name, dictionaries, opts)`.
- `ListGlossaries(ctx, opts)` and `GetGlossary(ctx, id)`: metadata (`ID`, `Name`,
  `Dictionaries` with `EntryCount`, `CreationTime` as a `time.Time`), without entries.
- `UpdateGlossary(ctx, id, opts)`: changes the name and merges
  `UpdateGlossaryOptions.Dictionaries` into the glossary; only the fields set
  are sent.
- `UpdateGlossaryName(ctx, id, name, opts)`.
- `UpdateGlossaryDictionary(ctx, id, dictionary, opts)`: merges entries into one
  dictionary, creating it if missing.
- `ReplaceGlossaryDictionary(ctx, id, dictionary, opts)`: replaces one
  dictionary's entries.
- `GetGlossaryDictionaryEntries(ctx, id, pair)`: one dictionary's entries;
  `ErrNotFound` if it does not exist.
- `DeleteGlossaryDictionary(ctx, id, pair)` and `DeleteGlossary(ctx, id)`.

Methods that send a body take an options struct (`CreateGlossaryOptions`,
`UpdateGlossaryOptions`, …; `nil` for none), which also leaves room for new API
parameters.

An empty id, language or name, no dictionaries on create, and an invalid term are
an `*ArgumentError`. `UpdateGlossary` sends a dictionary without entries as
given, and treats an empty `Name` as unset.

### Improving text (write)

`RephraseText` rewrites a text, optionally in a writing style or tone;
`CorrectText` only fixes spelling and grammar; `RephraseTexts` and
`CorrectTexts` are the list variants.

```go
improved, err := client.RephraseText(ctx, "How are you?", &deepl.RephraseTextOptions{
	TargetLang:   "en-US", // "" keeps the language of the input
	WritingStyle: deepl.WritingStyleBusiness,
}) // or Tone: deepl.WritingToneConfident
if err != nil {
	log.Fatal(err)
}
fmt.Println(improved.Text, improved.DetectedSourceLang, improved.TargetLang)

corrected, err := client.CorrectTexts(ctx, []string{"this is a example", "an other one"}, nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(corrected[0].Text, corrected[1].Text)
```

`RephraseTextOptions` has `TargetLang`, `WritingStyle` and `Tone`;
`CorrectTextOptions` has `TargetLang`. Whether a writing style and a tone can be
combined is decided by the API. An empty text or text list is an
`*ArgumentError`, and a response with fewer or more results than texts sent is an
`*Error`.

### Languages and usage

```go
targets, err := client.ListTargetLanguages(ctx, nil) // also ListSourceLanguages
if err != nil {
	log.Fatal(err)
}
for _, lang := range targets {
	// SupportsFormality is set on target languages, nil on source languages.
	fmt.Printf("%s (%s) formality=%v\n", lang.Code, lang.Name, *lang.SupportsFormality)
}

pairs, err := client.ListGlossaryLanguages(ctx, nil) // source/target pairs usable in glossaries
if err != nil {
	log.Fatal(err)
}
fmt.Println(len(pairs), pairs[0].SourceLang, pairs[0].TargetLang)

usage, err := client.GetUsage(ctx)
if err != nil {
	log.Fatal(err)
}
if usage.AnyCharacterLimitReached() {
	log.Println("a character limit has been reached this billing period")
}
if c := usage.Character; c != nil {
	fmt.Printf("characters: %d of %d\n", c.Count, c.Limit)
}
```

`GetUsage` groups the API's count/limit pairs into `UsageDetail`s (`Count`,
`Limit`, `LimitReached()`): `Character` (account-wide), `APIKeyCharacter` (this
API key), `SpeechToTextMinutes` and `SpeechToSpeechMinutes`. A detail is `nil`
when the account does not have it. It also returns the per-product usage
(`Products`) and the billing period (`StartTime`, `EndTime`, zero when absent; a
malformed time is an `*Error`). `AnyCharacterLimitReached` considers only `Character` and
`APIKeyCharacter`.

`ListSourceLanguages` and `ListTargetLanguages` return upper-case codes (`EN`,
`PT-BR`), like `TextResult.DetectedSourceLang`; `ListGlossaryLanguages` returns
codes as the API sends them (`en`, `de`). Each takes an options struct (`nil` for
none, or `ListSourceLanguagesOptions`, `ListTargetLanguagesOptions`,
`ListGlossaryLanguagesOptions`) whose `Include` adds beta languages
(`deepl.LanguageIncludeBeta`) or ones relying on external providers
(`deepl.LanguageIncludeExternal`).

`ListLanguageResources` lists the API resources (`translate_text`, `glossary`,
`write`, …) and their features, keyed by feature name, each with whether it
needs support from the source and/or target language; its options struct
(`ListLanguageResourcesOptions`) has no fields yet.
`ListLanguagesForResource` returns the languages of one resource, with codes as
the API sends them, their `Status` (a `LanguageStatus`: `LanguageStatusStable`,
`LanguageStatusBeta`, `LanguageStatusEarlyAccess`), whether each is usable as
source and target, and their features. Its `ListLanguagesForResourceOptions.Include`
works as above. Resource names and include values accept any string. An empty
resource is an `*ArgumentError`.

```go
resources, err := client.ListLanguageResources(ctx, nil)
if err != nil {
	log.Fatal(err)
}
for _, r := range resources {
	if f, ok := r.Features["formality"]; ok && f.NeedsTargetSupport {
		fmt.Println(r.Name, "needs a target language that supports formality")
	}
}

langs, err := client.ListLanguagesForResource(ctx, deepl.LanguageResourceNameWrite,
	&deepl.ListLanguagesForResourceOptions{Include: []deepl.LanguageInclude{deepl.LanguageIncludeBeta}})
if err != nil {
	log.Fatal(err)
}
for _, l := range langs {
	_, tone := l.Features["tone"]
	fmt.Println(l.Code, l.Name, l.Status, l.UsableAsSource, l.UsableAsTarget, tone)
}
```

### Style rules

A style rule list holds configured rules and custom instructions for one
language and is applied with `Customizations.StyleRuleID` in
`TranslateTextOptions` and the `StyleRuleID` option of `TranslateDocumentOptions`. Every method that takes a style rule takes its
`deepl.StyleRuleID`; every method that takes a custom instruction takes its
`deepl.CustomInstructionID`.

```go
rule, err := client.CreateStyleRule(ctx, "My Style", "de", &deepl.CreateStyleRuleOptions{
	ConfiguredRules:    deepl.ConfiguredRules{"punctuation": {"apostrophe": "use_curly_apostrophes"}},
	CustomInstructions: []deepl.CustomInstructionInput{{Label: "Tone", Prompt: "Use a warm tone."}},
})
if err != nil {
	log.Fatal(err)
}

instruction, err := client.CreateStyleRuleCustomInstruction(ctx, rule.ID,
	deepl.CustomInstructionInput{
		Label:      "Currency",
		Prompt:     "Put currency symbols before the amount.",
		SourceLang: "en",
	}, nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(instruction.ID)

res, err := client.TranslateText(ctx, "It costs 100 dollars.", "DE",
	&deepl.TranslateTextOptions{SourceLang: "EN",
		Customizations: &deepl.TranslationCustomizations{StyleRuleID: rule.ID}})
if err != nil {
	log.Fatal(err)
}
fmt.Println(res.Text)

if err := client.DeleteStyleRule(ctx, rule.ID); err != nil {
	log.Fatal(err)
}
```

`ConfiguredRules` is a `map[string]map[string]string` (category to rule to
value, in the API's snake_case), sent and returned as given.

Methods:

- `CreateStyleRule(ctx, name, lang, opts)`: `CreateStyleRuleOptions` has
  `ConfiguredRules` and `CustomInstructions`; unset ones are not sent.
- `ListStyleRules(ctx, opts)`: one page, a `StyleRulesPage`.
  `ListStyleRulesOptions` has `Page` (0-based), `PageSize` (API default 10) and
  `Detailed` (`bool`: include configured rules and custom instructions); zero
  and `false` are not sent. The API returns no total count: request pages until
  one holds fewer than `PageSize` entries (10 by default) or none.
- `GetStyleRule(ctx, id)`: one list with its rules and instructions.
- `UpdateStyleRuleName(ctx, id, name, opts)`.
- `UpdateStyleRuleConfiguredRules(ctx, id, configuredRules, opts)`: replaces all
  configured rules; the request body is the map itself.
- `DeleteStyleRule(ctx, id)`.
- `CreateStyleRuleCustomInstruction(ctx, id, input, opts)`: returns the new
  `CustomInstruction`; retried like a create.
- `GetStyleRuleCustomInstruction(ctx, id, instructionID)`.
- `UpdateStyleRuleCustomInstruction(ctx, id, instructionID, input, opts)`:
  replaces label, prompt and source language.
- `DeleteStyleRuleCustomInstruction(ctx, id, instructionID)`.

`CustomInstructionInput` has `Label`, `Prompt` and `SourceLang` (`""` is not
sent). `StyleRule` has `ID`, `Name`, `CreationTime` and `UpdatedTime`
(`time.Time`), `Lang`, `Version`, and `ConfiguredRules` and `CustomInstructions`
(`nil` when the response leaves them out, as in a list without `Detailed`).

An empty id, name, language, label or prompt is an `*ArgumentError`.

### Style profiles

A style profile links glossaries, style rule lists and translation memories
under one id and is applied with the `StyleProfileID` option of
`TranslateTextOptions` and `TranslateDocumentOptions`. Every method that takes a
style profile takes its `deepl.StyleProfileID`.

```go
profile, err := client.CreateStyleProfile(ctx, "Legal, German",
	&deepl.CreateStyleProfileOptions{
		Industry:     "Legal",
		GlossaryIDs:  []deepl.GlossaryID{"a74d88fb-…"},
		StyleRuleIDs: []deepl.StyleRuleID{"b2c5e1f0-…"},
	})
if err != nil {
	log.Fatal(err)
}

res, err := client.TranslateText(ctx, "The parties agree as follows.", "DE",
	&deepl.TranslateTextOptions{SourceLang: "EN", StyleProfileID: profile.ID})
if err != nil {
	log.Fatal(err)
}
fmt.Println(res.Text)

profile, err = client.UpdateStyleProfile(ctx, profile.ID,
	&deepl.UpdateStyleProfileOptions{Description: deepl.Ptr("")}) // clears it
if err != nil {
	log.Fatal(err)
}

if err := client.DeleteStyleProfile(ctx, profile.ID); err != nil {
	log.Fatal(err)
}
```

Methods:

- `ListStyleProfiles(ctx, opts)`: one page, a `StyleProfilesPage` with
  `StyleProfiles` and `TotalCount`, of the style profiles available to the
  account, newest first, shared ones included. `ListStyleProfilesOptions` has
  `Page` (0-based) and `PageSize` (API default 10, at most 100); both are `int`,
  and 0 is not sent.
- `CreateStyleProfile(ctx, name, opts)`: only `name` is required. If a linked id
  cannot be used, the API rejects the request and creates nothing.
- `GetStyleProfile(ctx, id)`.
- `UpdateStyleProfile(ctx, id, opts)`: sends only the fields set; with `nil`
  options the body is `{}`.
- `DeleteStyleProfile(ctx, id)`: the linked components are not deleted.

`CreateStyleProfileOptions` has `Description` and `Industry` (`string`),
`GlossaryIDs` (highest priority first), `StyleRuleIDs`, `TranslationMemoryIDs`,
and `GlossaryPriorityOrderEnabled` (`*bool`). Unset fields are not sent; an empty
non-nil slice is sent as given. List elements are validated by the API.
`UpdateStyleProfileOptions` has the same fields plus `Name` (`""` leaves it
unchanged); there `Description` and `Industry` are `*string`, and `deepl.Ptr("")`
clears one. A non-nil slice replaces the linked components of that kind in full;
an empty one unlinks all of them.

`StyleProfile` has `ID`, `Name`, `Description` and `Industry` (`""` when
absent), `GlossaryIDs`, `StyleRuleIDs`, `TranslationMemoryIDs`,
`GlossaryPriorityOrderEnabled`, and `CreationTime` and `UpdatedTime`
(`time.Time`).

An empty id or name is an `*ArgumentError`.

### Spoken terms

A spoken terms collection holds terms, one list per language, that speech
recognition should recognize. Every method that takes a collection takes its
`deepl.SpokenTermsID`.

```go
terms, err := client.CreateSpokenTerms(ctx, "Technical Terms",
	[]deepl.SpokenTermsEntries{{Lang: "en", Entries: []string{"DeepL", "webhook"}}}, nil)
if err != nil {
	log.Fatal(err)
}

terms, err = client.UpdateSpokenTerms(ctx, terms.ID, &deepl.UpdateSpokenTermsOptions{
	TermLists: []deepl.SpokenTermsEntries{{Lang: "en", Entries: []string{"endpoint"}}},
}) // merges "endpoint" into the English list
if err != nil {
	log.Fatal(err)
}

entries, err := client.GetSpokenTermsEntries(ctx, terms.ID, "en")
if err != nil {
	log.Fatal(err)
}
fmt.Println(entries.Entries) // [DeepL endpoint webhook]

if err := client.DeleteSpokenTerms(ctx, terms.ID); err != nil {
	log.Fatal(err)
}
```

Methods:

- `CreateSpokenTerms(ctx, name, termLists, opts)`: one `SpokenTermsEntries` per
  language.
- `ListSpokenTerms(ctx, opts)`: every collection of the account, without the terms.
- `GetSpokenTerms(ctx, id)`: one collection, without the terms.
- `UpdateSpokenTerms(ctx, id, opts)`: sends only the fields set; with `nil`
  options the body is `{}`. `UpdateSpokenTermsOptions` has `Name` (`""` leaves it
  unchanged) and `TermLists`, whose terms are merged into the list of the same
  language (created if missing); `nil` is not sent.
- `DeleteSpokenTerms(ctx, id)`.
- `GetSpokenTermsEntries(ctx, id, lang)`: the terms of one language.
- `ReplaceSpokenTermsList(ctx, id, entries, opts)`: replaces the list of
  `entries.Lang`, or adds it; returns its `SpokenTermsList`.
- `DeleteSpokenTermsList(ctx, id, lang)`.

`SpokenTerms` has `ID`, `Name`, `CreationTime` (`time.Time`) and `TermLists`
(`[]SpokenTermsList`, each with `Lang` and `EntryCount`). `SpokenTermsEntries`
has `Lang` and `Entries` (`[]string`).

Each term is trimmed of surrounding white space and sent trimmed, one per line.
An empty id, name or language, and a term that is empty after trimming or
contains a C0 or C1 control character (a tab or newline included), U+2028 or
U+2029, is an `*ArgumentError`.

### Translation memories

A translation memory holds source segments with their translations and is
applied with `Customizations.TranslationMemories` in `TranslateTextOptions` and
the `TranslationMemoryID` and `TranslationMemoryIDs` options of `TranslateDocumentOptions`. Every method that takes a translation memory takes
its `deepl.TranslationMemoryID`; the job methods take a
`deepl.TranslationMemoryJobID`.

```go
tms, err := client.ListTranslationMemories(ctx,
	&deepl.ListTranslationMemoriesOptions{PageSize: 25})
if err != nil {
	log.Fatal(err)
}
fmt.Println(tms.TotalCount, len(tms.TranslationMemories))

id := deepl.TranslationMemoryID("a74d88fb-…")
tm, err := client.GetTranslationMemory(ctx, id)
if err != nil {
	log.Fatal(err)
}
fmt.Println(tm.Name, tm.SegmentCount)

// Page through the segments.
segOpts := &deepl.ListTranslationMemorySegmentsOptions{PageSize: 100}
for {
	page, err := client.ListTranslationMemorySegments(ctx, id, segOpts)
	if err != nil {
		log.Fatal(err)
	}
	for _, seg := range page.Segments {
		fmt.Println(seg.SourceText, len(seg.Targets))
	}
	if page.NextPageCursor == "" {
		break
	}
	segOpts.PageCursor = page.NextPageCursor
}

if err := client.DeleteTranslationMemory(ctx, id); err != nil {
	log.Fatal(err)
}
```

Import and export of TMX files wait for a job; the deadline of `ctx` bounds the
whole call, so set one:

```go
ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
defer cancel()

// Import a TMX file: create the job, upload the file, wait for the job.
job, err := client.ImportTranslationMemoryFile(ctx, "legal.tmx",
	&deepl.ImportTranslationMemoryOptions{DisplayName: "Legal"})
if err != nil {
	var jobErr *deepl.TranslationMemoryJobError
	if errors.As(err, &jobErr) {
		// The job exists: resume with client.WaitForTranslationMemoryJob(ctx, jobErr.JobID).
		log.Fatalf("job %s: %v", jobErr.JobID, err)
	}
	log.Fatal(err)
}
imported := job.TranslationMemoryID

// Export to a TMX file: create the job, wait for it, download the file.
if _, err := client.ExportTranslationMemoryFile(ctx, imported, "legal-export.tmx", nil); err != nil {
	log.Fatal(err)
}
```

The same import step by step, from any `io.Reader`:

```go
f, err := os.Open("legal.tmx")
if err != nil {
	log.Fatal(err)
}
defer f.Close()
info, err := f.Stat()
if err != nil {
	log.Fatal(err)
}

imp, err := client.CreateTranslationMemoryImport(ctx, "legal.tmx", info.Size(),
	&deepl.CreateTranslationMemoryImportOptions{DisplayName: "Legal"})
if err != nil {
	log.Fatal(err)
}
if err := client.UploadTranslationMemoryImport(ctx, imp, f, nil); err != nil {
	log.Fatal(err)
}
job, err := client.WaitForTranslationMemoryJob(ctx, imp.JobID)
if err != nil {
	log.Fatal(err)
}
fmt.Println(job.TranslationMemoryID)
```

Methods:

- `ListTranslationMemories(ctx, opts)`: one page, a `TranslationMemoriesPage` with
  `TranslationMemories` and `TotalCount`. `ListTranslationMemoriesOptions` has
  `Page` (0-based) and `PageSize` (API default 10, at most 100); both are `int`,
  and 0 is not sent.
- `GetTranslationMemory(ctx, id)`.
- `DeleteTranslationMemory(ctx, id)`: deletes it with all its segments.
- `ListTranslationMemorySegments(ctx, id, opts)`: one page of segments, each a
  source segment with its `Targets`. Pages are cursor-based: pass the page's
  `NextPageCursor` as `PageCursor`; it is `""` on the last page.
  `ListTranslationMemorySegmentsOptions` has `PageSize` (`int`, 1..100, API
  default 50), `PageCursor`, `FilterText` (segments whose source or a translation
  contains it, at least 2 characters) and `FilterCaseSensitive` (`bool`);
  unset fields are not sent. `TotalCount` is the translation
  memory's total and is not reduced by `FilterText`.
- `CreateTranslationMemoryImport(ctx, filename, contentLength, opts)`: creates an
  import job for a TMX file of `contentLength` bytes and returns its `JobID`, the
  pre-signed `UploadURL` and `ExpiresAt`.
  `CreateTranslationMemoryImportOptions` has `ContentType` (`""` is not sent; the
  API uses `application/xml`) and `DisplayName` (the new translation memory's
  name).
- `CreateTranslationMemoryExport(ctx, id, opts)`: creates an export job and
  returns its `JobID` and `TranslationMemoryID`. If a recent export is still
  available, the API returns that job and `ReusedExisting` is `true`. Retried
  like a create.
- `GetTranslationMemoryJob(ctx, jobID)`: the state of an import or export job.
- `UploadTranslationMemoryImport(ctx, imp, r, opts)`: `PUT`s the content of `r`
  (non-empty, at most 1 GB, buffered in memory) to the import's pre-signed upload
  URL. `UploadTranslationMemoryImportOptions` has `ContentType` (`""` means
  `application/xml`); it must match the one declared on the job. The API notices
  the upload asynchronously, so the job keeps reporting `awaiting_input` for a
  while.
- `WaitForTranslationMemoryJob(ctx, jobID)`: polls the job every 5 s and returns
  it once `completed`. A `failed` or `expired` job is an `*Error` matching
  `ErrTranslationMemoryJobFailed` with the job's error message. Only `ctx`
  bounds the wait: an import whose file is never uploaded does not finish on its
  own. Unknown statuses keep polling.
- `DownloadTranslationMemoryExportFile(ctx, job, outputPath)`: downloads a
  completed export's TMX file to `outputPath`, which must not exist (checked
  before any request; the `*fs.PathError` from `os`). The file is removed on
  failure. A job without a download URL is an `*ArgumentError` (an `*Error`
  inside the export helpers, where the API supplied the URL).
  `DownloadTranslationMemoryExport(ctx, job, w)` streams it to an `io.Writer`
  instead.
- `ImportTranslationMemory(ctx, r, filename, opts)` and
  `ImportTranslationMemoryFile(ctx, inputPath, opts)`: create the import job,
  upload the file and wait until the job is completed;
  `TranslationMemoryID` of the returned job is the new translation memory.
  `ImportTranslationMemoryOptions` has `DisplayName` and `ContentType`.
- `ExportTranslationMemory(ctx, id, w, opts)` and
  `ExportTranslationMemoryFile(ctx, id, outputPath, opts)`: create the export
  job, wait until it is completed and download the file.

The upload and download URLs are storage outside the DeepL API: those requests
carry neither the auth key nor the `WithHeaders` headers, only the User-Agent
(a `User-Agent` set with `WithHeaders` included). A non-2xx answer from them is
an `*Error` without a kind (a 403 does not match `ErrAuthorization`) with
`StatusCode` set; 429 and 5xx are retried and have `ShouldRetry` set.

The import and export helpers return an `*ArgumentError` for invalid arguments
and a `*fs.PathError` for an input file that cannot be opened or an output path
that exists or cannot be created, all before any request. Once the job was
created, every failure, a cancelled or expired `ctx` included, is a
`*deepl.TranslationMemoryJobError`: `JobID` is set and `Job` holds the last
status fetched (`nil` before the first status request), so you can resume with
`WaitForTranslationMemoryJob` instead of starting over.

`TranslationMemory` has `ID`, `Name`, `SourceLang`, `TargetLangs`,
`SegmentCount`, and `CreationTime` and `UpdatedTime` (`time.Time`, zero when
absent). Segment times (`CreationTime`, `UpdatedTime`, `LastUsedTime`) are also
zero when absent.

`TranslationMemoryJob` flattens the API's nested objects: `ID`, `Operation`
(`TranslationMemoryJobOperationImport` or `…Export`), `Product`, `Status`,
`CreationTime` and `UpdatedTime`, and, empty or zero when absent,
`TranslationMemoryID`, `DisplayName`, `SourceContentType`, `SourceContentLength`
(import), `RequiredAction`, `DownloadURL`, `ExpiresAt`, `ErrorMessage` and
`SkippedSegmentCount`. `TranslationMemoryID` is the translation memory the job
imports into or exports from; for an import it is set once the job completed.
`Done()` reports `completed`.
`TranslationMemoryJobStatus` is an open enum:
`TranslationMemoryJobStatusAwaitingInput`, `…Processing`, `…Completed`,
`…Failed`, `…Expired`, or any other value the API returns.

### Example documents

An example document is a document of yours that translations can follow; pass
its id in `Customizations.ExampleDocumentIDs` of `TranslateTextOptions`. Only
fully imported example documents exist, and their content cannot be read back.

```go
job, err := client.ImportExampleDocumentFile(ctx, "newsletter.docx",
	&deepl.ImportExampleDocumentOptions{DisplayName: "Member newsletter"})
if err != nil {
	return err
}
doc, err := client.GetExampleDocument(ctx, job.ExampleDocumentID)
```

- `ListExampleDocuments(ctx, opts)`: one page, newest first, and `TotalCount`.
  `ListExampleDocumentsOptions` has `Page` (0-based) and `PageSize` (API
  default 10, at most 100); 0 is not sent.
- `GetExampleDocument(ctx, id)` and `DeleteExampleDocument(ctx, id)`. Deleting
  an already deleted example document succeeds.
- `CreateExampleDocumentImport(ctx, filename, contentLength, opts)`: creates an
  import job and returns its `JobID`, the pre-signed `UploadURL` and
  `ExpiresAt`. The extension of `filename` decides how the file is read.
  `CreateExampleDocumentImportOptions` has `ContentType` and `DisplayName`
  (`""` is not sent; the API names the document after the file). At the
  account's example document limit the error matches `ErrQuotaExceeded`.
  Retried like a create.
- `UploadExampleDocumentImport(ctx, imp, r, opts)`: `PUT`s the content of `r`
  (non-empty, at most 1 GB, buffered in memory) to the upload URL, as for
  translation memories. `UploadExampleDocumentImportOptions` has `ContentType`
  (`""` means `application/octet-stream`).
- `GetExampleDocumentJob(ctx, jobID)` and `WaitForExampleDocumentJob(ctx,
  jobID)`: the job's state, and polling every 5 s until it is `completed`. A
  `failed` or `expired` job is an `*Error` matching
  `ErrExampleDocumentJobFailed`. Only `ctx` bounds the wait.
- `ImportExampleDocument(ctx, r, filename, opts)` and
  `ImportExampleDocumentFile(ctx, inputPath, opts)`: create the job, upload the
  file and wait; `ExampleDocumentID` of the returned job is the new example
  document. `ImportExampleDocumentOptions` has `DisplayName` and `ContentType`.
  Errors are as for the translation memory import helpers, with
  `*deepl.ExampleDocumentJobError` in place of `*deepl.TranslationMemoryJobError`.

`ExampleDocument` has `ID`, `Name`, `SourceLang` (detected during the import)
and `CreationTime`. `ExampleDocumentJob` flattens the API's nested objects like
`TranslationMemoryJob`: `ID`, `Operation`, `Product`, `Status`, `CreationTime`,
`UpdatedTime`, `ExampleDocumentID`, `DisplayName`, `SourceContentType`,
`SourceContentLength`, `RequiredAction`, `ErrorMessage` and `SkippedChunkCount`
(a non-zero count is not a failure). `Done()` reports `completed`.
`ExampleDocumentJobStatus` is an open enum with the same values as
`TranslationMemoryJobStatus`.

### Admin API

`AdminClient` manages the developer keys of an organization and reads its usage
analytics. It needs an admin key, which cannot translate. `NewAdminClient`
takes the same options as `New` (see [Configuration](#configuration)); without
`WithServerURL` it uses `https://api.deepl.com` for every key.

```go
admin, err := deepl.NewAdminClient(os.Getenv("DEEPL_ADMIN_KEY"))
if err != nil {
	log.Fatal(err)
}

key, err := admin.CreateDeveloperKey(ctx, &deepl.CreateDeveloperKeyOptions{Label: "staging"})
if err != nil {
	log.Fatal(err)
}
keys, err := admin.ListDeveloperKeys(ctx, nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(len(keys))

key, err = admin.RenameDeveloperKey(ctx, key.ID, "staging (EU)", nil)
if err != nil {
	log.Fatal(err)
}
key, err = admin.SetDeveloperKeyUsageLimits(ctx, key.ID,
	deepl.DeveloperKeyUsageLimitsUpdate{
		Characters:               deepl.UsageLimit(500000), // 0 blocks that usage
		SpeechToTextMilliseconds: deepl.NoUsageLimit(),     // sent as null
		// SpeechToSpeechMilliseconds not set: unchanged
	}, nil)
if err != nil {
	log.Fatal(err)
}
key, err = admin.DeactivateDeveloperKey(ctx, key.ID, nil) // permanent
if err != nil {
	log.Fatal(err)
}

start := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
end := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
report, err := admin.GetUsageAnalytics(ctx, start, end,
	&deepl.GetUsageAnalyticsOptions{GroupBy: deepl.AdminUsageGroupByKeyAndDay})
if err != nil {
	log.Fatal(err)
}
fmt.Println(report.TotalUsage.TotalCharacters)

tags, err := admin.GetCustomTagUsageAnalytics(ctx, start, end,
	&deepl.GetCustomTagUsageAnalyticsOptions{AggregateBy: deepl.UsageAggregateByDay})
if err != nil {
	log.Fatal(err)
}
pairs, err := admin.GetLanguagePairUsageAnalytics(ctx, start, end,
	&deepl.GetLanguagePairUsageAnalyticsOptions{GroupBy: deepl.LanguagePairUsageGroupByKey})
if err != nil {
	log.Fatal(err)
}
fmt.Println(len(tags.Usage), len(pairs.LanguagePairUsages))
```

- **Developer keys**: every method that takes a key takes its
  `deepl.DeveloperKeyID`, and returns an `*ArgumentError` for an empty one.
  `DeveloperKey` has `ID`, `IsDeactivated`, `Label`, `CreationTime` and
  `DeactivatedTime` (zero when absent) and `UsageLimits`; in
  `DeveloperKeyUsageLimits` a `nil` limit means unlimited.
  `CreateDeveloperKey` never creates a second key on a retry.
- **`SetDeveloperKeyUsageLimits`**: each field of
  `DeveloperKeyUsageLimitsUpdate` is a `UsageLimitUpdate`; the zero value is not
  sent and keeps the current limit, `deepl.UsageLimit(n)` sets it and
  `deepl.NoUsageLimit()` removes it.
- **Dates**: `startDate` and `endDate` are `time.Time` and go out as the UTC
  calendar day of that moment, so local midnight in UTC+2
  (`2026-10-20T00:00+02:00`) is sent as `2026-10-19`. Use UTC midnight for a
  calendar day. Both days are included; an end day before the start day is an
  `*ArgumentError`, and the API requires `endDate` after `startDate` and at most
  366 days later. Report dates are UTC midnight.
- **Options**: `GetUsageAnalyticsOptions.GroupBy` (`AdminUsageGroupByKey`,
  `AdminUsageGroupByKeyAndDay`); `GetCustomTagUsageAnalyticsOptions` with
  `AggregateBy` (`UsageAggregateByPeriod`, the API default, or
  `UsageAggregateByDay`) and `Page`; `GetLanguagePairUsageAnalyticsOptions` with
  `GroupBy` (`LanguagePairUsageGroupByKey`), `AggregateBy` and `Page`. Pass a
  report's `NextPage` as `Page` for the following page; it is `nil` on the last
  one. The enums are open: any other string is sent as given, and reports
  return the API's value as is (`GetUsageAnalytics` reports the key-and-day
  grouping as `keyAndDay`).
- **Reports**: `AdminUsageReport` (`TotalUsage`, `StartDate`, `EndDate`,
  `GroupBy`, `KeyUsages`, `KeyAndDayUsages`), `CustomTagUsageReport`
  (`AggregateBy`, `StartDate`, `EndDate`, `NextPage`, `Usage`) and
  `LanguagePairUsageReport` (`GroupBy`, `AggregateBy`, `StartDate`, `EndDate`,
  `NextPage`, `LanguagePairUsages`, empty for accounts without language
  pair-level data). Absent values are zero.

### Errors

API and connection failures are a `*deepl.Error` with `Message` (the API's
error message), `StatusCode` (0 when no response arrived or the failure was found in a
successful response) and `ShouldRetry`.
Match its kind with `errors.Is`:

| Sentinel | Meaning |
|---|---|
| `deepl.ErrAuthorization` | 401 or 403: the auth key is invalid or not authorized |
| `deepl.ErrNotFound` | 404, or no dictionary in a glossary entries response |
| `deepl.ErrTooManyRequests` | 429 after all retries |
| `deepl.ErrQuotaExceeded` | 456: quota exceeded |
| `deepl.ErrConnection` | no HTTP response: DNS, connect, timeout, reset, TLS, proxy error |
| `deepl.ErrDocumentNotReady` | 503 on a document download after all retries: the translation is not done |
| `deepl.ErrDocumentTranslationFailed` | a document translation reached the error state |
| `deepl.ErrTranslationMemoryJobFailed` | a translation memory job failed or expired |
| `deepl.ErrExampleDocumentJobFailed` | an example document import job failed or expired |

Any other status (400, 5xx) and an unparseable response are a `*deepl.Error`
without a kind. Invalid arguments and client options are a `*deepl.ArgumentError`,
returned before any request. When the `ctx` you pass is cancelled or expires,
the call returns `ctx.Err()`. A single attempt that timed out (see
`WithRequestTimeout`) also matches `context.DeadlineExceeded`, so
`errors.Is(err, context.DeadlineExceeded)` alone does not mean `ctx` expired:
check `ctx.Err()`. `TranslateDocument`, `TranslateDocumentFile` and
the translation memory import and export helpers wrap every failure after the
upload or job creation in a `*deepl.DocumentTranslationError` that keeps the
document `Handle`, or a `*deepl.TranslationMemoryJobError` that keeps the `JobID`
and last `Job`, so you can resume instead of paying twice.

```go
_, err := client.TranslateText(ctx, "Hello", "DE", nil)
var deeplErr *deepl.Error
var argErr *deepl.ArgumentError
switch {
case errors.Is(err, deepl.ErrQuotaExceeded):
	// handle quota exhaustion
case errors.Is(err, context.DeadlineExceeded):
	// ctx expired, or one attempt timed out (see WithRequestTimeout):
	// check ctx.Err() to tell them apart
case errors.As(err, &deeplErr):
	log.Printf("status %d, retry may help: %v: %s",
		deeplErr.StatusCode, deeplErr.ShouldRetry, deeplErr.Message)
case errors.As(err, &argErr):
	log.Printf("invalid argument: %s", argErr.Message)
}
```

### Configuration

`New` takes the auth key and functional options; `NewAdminClient` takes the
same options:

```go
client, err := deepl.New("your-key:fx",
	deepl.WithServerURL("https://api.deepl.com"),
	deepl.WithHeaders(map[string]string{"X-Trace": "1"}),
	deepl.WithMaxRetries(3),
	deepl.WithRequestTimeout(20*time.Second),
	deepl.WithProxy("http://proxy.local:3128"),
	deepl.WithSendPlatformInfo(false),
	deepl.WithAppInfo("my-app", "1.2.0"),
)
if err != nil {
	log.Fatal(err)
}
fmt.Println(client != nil)
```

- **`WithServerURL`**: defaults to `https://api-free.deepl.com` for a Free key
  (`deepl.IsFreeAccountAuthKey`, a `:fx` suffix) and `https://api.deepl.com`
  otherwise. Any absolute `http` or `https` URL with a host; a path prefix is
  kept. A query, fragment or user information is an `*ArgumentError`.
- **`WithHeaders`**: sent with every DeepL API request (not to the translation
  memory upload and download URLs, which get only a `User-Agent`). Repeated
  options are merged. They win over the SDK's headers, `Authorization` and
  `User-Agent` included; `Content-Type`, `Content-Length`, `Transfer-Encoding`
  and `Host` keep the SDK's value. An invalid header name or a value with a
  control character is an `*ArgumentError`.
- **`WithMaxRetries`**: retries after the first attempt, default 5. See
  [Retries and timeouts](#retries-and-timeouts).
- **`WithRequestTimeout`**: per attempt, default 10 s. See
  [Retries and timeouts](#retries-and-timeouts).
- **`WithProxy`**: an `http` or `https` proxy URL. Without it, the standard
  `HTTPS_PROXY`/`NO_PROXY` environment variables apply.
- **`WithSendPlatformInfo`**, **`WithAppInfo`**: the User-Agent is
  `deepl-go/<version> (<os>) go/<go version> <appName>/<appVersion>`; the
  platform part is on by default, the app part only with `WithAppInfo`.
- **`WithHTTPClient`**: use your own `*http.Client`. Retries and `WithRequestTimeout`
  apply to it; the SDK's own proxy and TLS handling does not, so combining it
  with `WithProxy` or `WithInsecureSkipVerify` is an `*ArgumentError`: set the
  proxy and TLS options on the client's transport instead.
- **`WithInsecureSkipVerify(true)`**: disables TLS certificate verification, for
  testing only.

Without `WithHTTPClient`, the client uses a clone of `http.DefaultTransport`
and, if that has been replaced by another `RoundTripper`, a transport of its own.

Other limits: JSON responses are read up to 10 MiB (glossary dictionary entries
up to 64 MiB), documents are buffered up to 100 MiB, translation memory and example document
uploads up to 1 GB. The API's error message is truncated to 200 characters.

#### Retries and timeouts

Requests are retried on 429, 5xx and transient network failures (timeouts,
connection resets and refusals, EOF, HTTP/2 stream resets, other `net.Error`s except
an unknown host), up to `WithMaxRetries`
times (default 5). TLS errors, a proxy's error answer and other transport errors
(too many redirects, a plain error from a custom `RoundTripper`) are returned at
once as `ErrConnection` with `ShouldRetry` false. Waits start at 1 s and grow
×1.6 up to 120 s, with ±23 % jitter. Calls that create a resource (document
upload, glossary, style rule, custom instruction, style profile, spoken terms,
translation memory import and export, example document import, and developer
key creation) retry only on
429 and on failures before the request was sent, so a retry never creates a
duplicate.

Two limits apply to every call:

- The deadline of the `ctx` you pass bounds the whole call: all attempts, the
  waits between them, and for the document and translation memory helpers the
  polling and the download. The methods that wait (`WaitForDocument`,
  `TranslateDocument`, `ImportTranslationMemory`, …) have no timeout of their
  own: give them a `ctx` with a deadline.
- `WithRequestTimeout` bounds one attempt, not the call (default 10 s, and while
  retries remain at least the wait before the next retry). For a streamed
  download (`DownloadDocument`, `DownloadTranslationMemoryExport`, …) it is an
  idle timeout: it covers the wait for the response and for each further piece of
  the body, so a stalled body ends with `ErrConnection` and
  `context.DeadlineExceeded` instead of hanging until `ctx` ends. While a request
  body is being sent, it restarts with every chunk the transport takes, so a slow
  upload is not cut. An attempt that times out is an `*Error` that matches
  `ErrConnection` and `context.DeadlineExceeded`, never `context.Canceled`, and
  is retried within the budget. A translate or write request that timed out is
  sent again and may be billed again; set a long enough timeout or
  `WithMaxRetries(0)` if that matters.

### Per-request options

`WithHeaders`, `WithRequestTimeout` and `WithMaxRetries` are also accepted as
trailing arguments of every network method. `WithRequestTimeout` and
`WithMaxRetries` override the client's value for that call; `WithHeaders` is
merged over the client's headers. `WithExtraBodyParameters` exists for calls
only: it adds fields to the request body, for API parameters the SDK does not
model yet.

```go
result, err := client.TranslateText(ctx, "Hello", "DE", nil,
	deepl.WithRequestTimeout(30*time.Second),
	deepl.WithMaxRetries(0),
	deepl.WithHeaders(map[string]string{"X-Trace-Id": "abc"}),
	deepl.WithExtraBodyParameters(map[string]any{"enable_beta_languages": true}),
)
if err != nil {
	log.Fatal(err)
}
fmt.Println(result.Text)
```

Extra body parameters are added last and replace SDK fields with the same key. In
a JSON body a `nil` value is sent as `null`; in a form or multipart body it
removes the field. A call that sends no request body (a `GET` or `DELETE`) is an
`*ArgumentError`.

### Testing your code

Fake the API with `httptest` and point the client at it. `WithMaxRetries(0)`
makes an error answer fail at once instead of being retried:

```go
srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprint(w, `{"translations":[{"detected_source_language":"EN","text":"Hallo","billed_characters":5}]}`)
}))
defer srv.Close()

client, err := deepl.New("test-key", deepl.WithServerURL(srv.URL), deepl.WithMaxRetries(0))
if err != nil {
	log.Fatal(err)
}
result, err := client.TranslateText(ctx, "Hello", "DE", nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(result.Text) // "Hallo"
```

To mock a failure in code that uses `errors.Is`, return an `*deepl.Error` with
the status: `&deepl.Error{StatusCode: 456}` matches `deepl.ErrQuotaExceeded`.

### Examples

Runnable examples are in `examples/`: `translate`, `rephrase`, `glossary` and
`document`. When running them, export the key rather than inlining it:

```bash
export DEEPL_AUTH_KEY=your-key:fx
go run ./examples/translate
```

## Migrating from v1

Version 2.0 is a breaking release. The module path changed, the package name did
not:

```bash
go get github.com/DeepL/deepl-go/v2@latest
```

Replace `github.com/DeepL/deepl-go` with `github.com/DeepL/deepl-go/v2` in your
imports. Version 1.x stays available under the old path. The rules behind the
renames:

- **Options.** `WithTimeout` is `WithRequestTimeout`. `Option` is now an
  interface accepted by `New` and by every method: `WithHeaders`,
  `WithRequestTimeout` and `WithMaxRetries` are `Option`s, `WithServerURL`,
  `WithProxy`, `WithHTTPClient`, `WithSendPlatformInfo`, `WithAppInfo` and
  `WithInsecureSkipVerify` are `ClientOption`s, and `WithExtraBodyParameters` is a
  `RequestOption`. A `[]deepl.Option` slice cannot be passed to `New` any more
  (Go does not convert slices of interfaces): declare a `[]deepl.ClientOption`
  (or a `[]deepl.RequestOption` for a call) and append to it. You cannot write
  your own `Option` func any more.
- **Per-request options.** Every network method ends in `...RequestOption`. The
  `ExtraBodyParameters` fields and `BaseRequestOptions` are gone: use
  `WithExtraBodyParameters`.
- **Optional values are in options structs.** The source language of text and
  document translation, the target language of write, and the rules and
  instructions of `CreateStyleRule` moved into the options. Custom instructions
  are a `CustomInstructionInput`, and a dictionary is addressed by a
  `LanguagePair`. The `…FromCSV` methods are gone: set `CSV` on a
  `GlossaryDictionaryEntries`. Every method that took no options struct and sends
  or filters something does now: `ListX(ctx)` is `ListX(ctx, nil)` (languages,
  glossaries, spoken terms, developer keys), and `CreateTranslationMemoryExport`
  takes options.
- **Typed ids instead of ref interfaces.** All `…Ref` interfaces are removed
  (`MultilingualGlossaryRef`, `StyleRuleRef`, `TranslationMemoryRef`,
  `TranslationMemoryJobRef`, `TranslationMemoryImportRef`, `DeveloperKeyRef`, …),
  and so is `TranslationMemoryUploadURL`. Pass `GlossaryID`, `StyleRuleID`, …
  (`glossary.ID`); `UploadTranslationMemoryImport` takes the
  `TranslationMemoryImport` itself. Options use the same ids: `Glossary` became
  `GlossaryID`, `StyleRule` became `StyleRuleID`, and so on. A resource's id field
  is `ID` (`DocumentHandle{ID, Key}`, `DeveloperKey.ID`, `StyleRule.ID`,
  `TranslationMemoryJob.ID`), with a typed value: `DocumentID`, `CustomInstructionID`,
  `TranslationMemorySegmentID` (`SourceSegmentID`, `TargetSegmentID`). The id
  lists of `StyleProfile` and its options (`GlossaryIDs`, `StyleRuleIDs`,
  `TranslationMemoryIDs`) are slices of typed ids instead of `[]string`.
- **Values instead of pointers.** Optional strings, enums, times, numbers and
  nested structs in results are values, and so are the paging and flag options
  (`Page`, `PageSize`, `Detailed`, `FilterCaseSensitive`). Drop the `*` and the
  `nil` check: `DocumentStatus.BilledCharacters`, `DocumentStatus.ErrorMessage`,
  `UsageProduct` fields, `Usage.StartTime`, `DeveloperKey.UsageLimits` and the
  admin report times, `TextResult.ModelTypeUsed`, `StyleProfile.Description`,
  `CustomInstruction.SourceLang`, `CreateStyleProfileOptions.Description` and
  `Industry`, `TranslationMemoryJob` fields and every `*time.Time`. A zero value means absent. Pointers remain only where zero is a
  real value (`Usage` details, developer-key limits, `Language.SupportsFormality`,
  the admin `Page` options and the reports' `NextPage`); `deepl.Ptr` makes one. `DocumentStatus.SecondsRemaining`
  is `TimeRemaining`, a `time.Duration`.
- **`Filename` option.** `TranslateDocumentOptions.Filename` is gone: the reader
  methods take `filename` as an argument and the `File` methods send the path's
  base name. To send another name, open the file and call `UploadDocument` or
  `TranslateDocument`.
- **Errors before the upload.** A missing input file or an existing output path is
  a `*fs.PathError`, returned as it is before any request. Only failures after the
  upload or job creation are wrapped.
- **Names.** "Multilingual" and the `Info` suffix are dropped (`Glossary`,
  `GlossaryDictionary`, `StyleRule`, `TranslationMemory`), `Lang` is used
  everywhere (`DetectedSourceLang`, `StyleRule.Lang`, `TranslationMemory.SourceLang`
  and `TargetLangs`, `CustomInstruction.SourceLang`, `WriteResult.TargetLang`),
  document methods start with the verb, and readers and writers get the main
  method names while the path variants end in `File`. `Get*Languages`
  (`GetSourceLanguages`, `GetTargetLanguages`, `GetGlossaryLanguages`,
  `GetLanguageResources`, `GetLanguagesForResource`) are `List…`, and
  `GetLanguagesForResourceOptions` is `ListLanguagesForResourceOptions`.
  `LanguageSupport.Status` and `LanguageFeature.Status` are a `LanguageStatus`.
- **No wait timeouts.** `WaitOptions` and every `Timeout` field are removed: put a
  deadline on `ctx`. Once an upload or job was created, every failure is a
  `*DocumentTranslationError{Handle, Err}` or `*TranslationMemoryJobError{JobID,
  Job, Err}`, ctx errors included. `Handle` is a value, not a pointer.
- **Errors.** `Error.HTTPStatusCode` is `Error.StatusCode`.
  `DocumentTranslationError` and `TranslationMemoryJobError` lost `Message`,
  `ShouldRetry` and `HTTPStatusCode`: use `errors.As` to reach the `*Error`. New
  sentinels: `ErrDocumentTranslationFailed` and `ErrTranslationMemoryJobFailed`.
  A timeout now matches `context.DeadlineExceeded`.
- **Pages.** `ListStyleRules`, `ListStyleProfiles` and `ListTranslationMemories`
  return a page struct (`StyleRulesPage`, `StyleProfilesPage`,
  `TranslationMemoriesPage`) with the items and `TotalCount` (the style rules page
  has none) instead of a slice. `TranslationMemorySegmentsPage.NextPageCursor` is a
  `string`.
- **Translation memory jobs.** `TranslationMemoryJob.Results`,
  `TranslationMemoryJobResult` and `TranslationMemoryJob.Result` are gone: the
  job has `Status`, `RequiredAction`, `DownloadURL`, `ExpiresAt`, `ErrorMessage`,
  `SkippedSegmentCount` and `TranslationMemoryID` directly. `OK()` is removed;
  `Done()` stays. After an import, `job.TranslationMemoryID` is the new translation
  memory.
- **Renamed types and constants.** `UsageLimit` and `NoUsageLimit` replace `Limit`
  and `Unlimited`; `UsageAggregateBy` replaces `CustomTagUsageAggregateBy`, with
  `UsageAggregateByDay` and `UsageAggregateByPeriod`; `LanguagePair` replaces
  `GlossaryLanguagePair`; `GetAllStyleRulesOptions` is `ListStyleRulesOptions`;
  `UploadTranslationMemoryFileOptions` is
  `UploadTranslationMemoryImportOptions`; `TranslationMemorySegmentsOptions` is
  `ListTranslationMemorySegmentsOptions`.
- **JSON.** The `UnmarshalJSON` methods of `Usage`, `TranslationMemoryJob`,
  `DeveloperKey`, `KeyUsage` and the admin reports are gone. The response models
  have `json` tags for the SDK's own form only: do not unmarshal raw API
  responses into them.

The methods and types you are most likely to use (`…` stands for the trailing
`...RequestOption`):

| v1 | v2 |
|---|---|
| `New(key, opts...)` with `[]deepl.Option` | `New(key, opts...)` with `[]deepl.ClientOption` |
| `WithTimeout(d)` | `WithRequestTimeout(d)` |
| `TranslateText(ctx, text, "EN", "DE", opts)` | `TranslateText(ctx, text, "DE", &TranslateTextOptions{SourceLang: "EN"}, …)` |
| `TranslateTextOptions{Glossary: ref, StyleRule: ref}` | `TranslateTextOptions{GlossaryID: id, StyleRuleID: id}` |
| `RephraseText(ctx, text, "en-US", opts)` | `RephraseText(ctx, text, &RephraseTextOptions{TargetLang: "en-US"}, …)` |
| `CorrectText(ctx, text, "", opts)` | `CorrectText(ctx, text, nil, …)` |
| `TranslateDocument(ctx, in, out, "EN", "DE", opts)` | `TranslateDocumentFile(ctx, in, out, "DE", &TranslateDocumentOptions{SourceLang: "EN"}, …)` |
| (new) | `TranslateDocument(ctx, r, filename, w, targetLang, opts, …)` |
| `TranslateDocumentUpload(ctx, path, "EN", "DE", opts)` | `UploadDocumentFile(ctx, path, "DE", opts, …)` |
| `TranslateDocumentUploadFromReader(…)` | `UploadDocument(ctx, r, filename, "DE", opts, …)` |
| `TranslateDocumentGetStatus(ctx, handle)` | `GetDocumentStatus(ctx, handle, …)` |
| `TranslateDocumentWaitUntilDone(ctx, handle, wait)` | `WaitForDocument(ctx, handle, …)` |
| `TranslateDocumentDownload(ctx, handle, path)` | `DownloadDocumentFile(ctx, handle, path, …)` |
| `TranslateDocumentDownloadToWriter(ctx, handle, w)` | `DownloadDocument(ctx, handle, w, …)` |
| `handle.DocumentID`, `handle.DocumentKey`, `status.DocumentID` | `handle.ID`, `handle.Key`, `status.ID` |
| `MultilingualGlossaryInfo.GlossaryID`, `StyleRuleInfo.StyleID`, `StyleProfile.StyleProfileID`, `SpokenTerms.SpokenTermsID`, `TranslationMemoryInfo.TranslationMemoryID`, `DeveloperKey.KeyID`, `TranslationMemoryJob.JobID` | `.ID` on each (`JobID` stays on `TranslationMemoryImport`, `TranslationMemoryExport` and `TranslationMemoryJobError`) |
| `status.SecondsRemaining` (`*int`) | `status.TimeRemaining` (`time.Duration`) |
| `CreateMultilingualGlossary(ctx, name, dicts, opts)` | `CreateGlossary(ctx, name, dicts, opts, …)` |
| `…MultilingualGlossary…FromCSV(…)` | `GlossaryDictionaryEntries{CSV: …}` |
| `GetMultilingualGlossary(ctx, ref)`, `ListMultilingualGlossaries(ctx)` | `GetGlossary(ctx, id, …)`, `ListGlossaries(ctx, opts, …)` |
| `GetMultilingualGlossaryDictionaryEntries(ctx, ref, "en", "de")` | `GetGlossaryDictionaryEntries(ctx, id, LanguagePair{SourceLang: "en", TargetLang: "de"}, …)` |
| `UpdateMultilingualGlossary(Name\|Dictionary)(ctx, ref, …, *BaseRequestOptions)` | `UpdateGlossary`, `UpdateGlossaryName`, `UpdateGlossaryDictionary` with their own options |
| `GetSourceLanguages(ctx)`, `GetTargetLanguages(ctx)`, `GetGlossaryLanguages(ctx)` | `ListSourceLanguages(ctx, nil)`, `ListTargetLanguages(ctx, nil)`, `ListGlossaryLanguages(ctx, nil)` |
| `GetLanguageResources(ctx)`, `GetLanguagesForResource(ctx, name, opts)` | `ListLanguageResources(ctx, nil)`, `ListLanguagesForResource(ctx, name, opts)` |
| `ListSpokenTerms(ctx)`, `ListDeveloperKeys(ctx)` | `ListSpokenTerms(ctx, nil)`, `ListDeveloperKeys(ctx, nil)` |
| `GetAllStyleRules(ctx, opts)` returning `[]StyleRuleInfo` | `ListStyleRules(ctx, opts, …)` returning a `StyleRulesPage` |
| `ListStyleProfiles(ctx, opts)`, `ListTranslationMemories(ctx, opts)` returning slices | the same names returning `StyleProfilesPage` and `TranslationMemoriesPage` |
| `CreateStyleRule(ctx, name, lang, rules, instr, opts)` | `CreateStyleRule(ctx, name, lang, &CreateStyleRuleOptions{ConfiguredRules: …, CustomInstructions: …}, …)` |
| `CreateStyleRuleCustomInstruction(ctx, ref, label, prompt, srcLang, opts)` | `CreateStyleRuleCustomInstruction(ctx, id, CustomInstructionInput{…}, opts, …)` |
| `UpdateStyleRuleCustomInstruction(ctx, ref, instrRef, label, prompt, srcLang, opts)` | `UpdateStyleRuleCustomInstruction(ctx, id, instructionID, CustomInstructionInput{…}, opts, …)` |
| `page.NextPageCursor == nil` on the last segments page | `page.NextPageCursor == ""` |
| `TranslationMemorySegmentsOptions{PageSize: &n}` | `ListTranslationMemorySegmentsOptions{PageSize: n}` |
| `UploadTranslationMemoryFile(ctx, imp, []byte, opts)` | `UploadTranslationMemoryImport(ctx, imp, r, opts, …)` |
| `WaitUntilTranslationMemoryJobDone(ctx, job, wait)` | `WaitForTranslationMemoryJob(ctx, jobID, …)` |
| `*job.Status`, `job.Result`, `job.OK()` | `job.Status` (a value), no `Result`; test for `TranslationMemoryJobStatusFailed` and `…Expired` yourself |
| `ImportTranslationMemoryFromFilepath`, `ExportTranslationMemoryToFilepath` | `ImportTranslationMemoryFile`, `ExportTranslationMemoryFile` (and the reader and writer forms `ImportTranslationMemory`, `ExportTranslationMemory`) |
| `DownloadTranslationMemoryExport(ctx, job, path)` (a path) | `DownloadTranslationMemoryExportFile(ctx, job, path, …)` |
| `DownloadTranslationMemoryExportToWriter(ctx, job, w)` | `DownloadTranslationMemoryExport(ctx, job, w, …)` (a writer: the same name now takes a different argument) |
| `TranslationMemorySegments`, `.SegmentCount` | `TranslationMemorySegmentsPage`, `.TotalCount` |
| `…Language` fields (`SourceLanguage`, `TargetLanguages`, `DetectedSourceLanguage`) | `SourceLang`, `TargetLangs`, `DetectedSourceLang` |
| `deepl.Limit(n)`, `deepl.Unlimited()` | `deepl.UsageLimit(n)`, `deepl.NoUsageLimit()` |
| `CustomTagUsageAggregateByDay`, `…Period` | `UsageAggregateByDay`, `UsageAggregateByPeriod` |
| `MultilingualGlossaryInfo`, `StyleRuleInfo`, `TranslationMemoryInfo` | `Glossary`, `StyleRule`, `TranslationMemory` |
| `err.(*Error).HTTPStatusCode` | `StatusCode` |

Behaviour that also changed is listed in the [changelog](CHANGELOG.md).

## Development

```bash
go build ./...
go test -race ./...    # offline tests; the real-API tests skip without a key
gofmt -l .             # must print nothing
go vet ./...
golangci-lint run
govulncheck ./...
bash ci/clean-repo-lint.sh
```

The real-API tests (`TestLive*`) run against the DeepL API when
`DEEPL_AUTH_KEY` is set, and the Admin API tests when `DEEPL_ADMIN_KEY` is set.
`DEEPL_SERVER_URL` overrides the server URL. They create and delete resources
on that account:

```bash
export DEEPL_AUTH_KEY=your-key:fx
go test -run '^TestLive' -v ./...
```

This project follows [Conventional Commits][conv] and [Keep a Changelog][kac]. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE).

[api-docs]: https://developers.deepl.com?utm_source=github&utm_medium=github-go-readme
[pro-account]: https://www.deepl.com/pro?utm_source=github&utm_medium=github-go-readme
[conv]: https://www.conventionalcommits.org/
[kac]: https://keepachangelog.com/
