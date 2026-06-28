# deepl-go

A Go client for the [DeepL API](https://developers.deepl.com).

## Features

- **Text translation** with the full option set — formality, glossaries,
  context, model selection, and tag handling
- **Document translation** — upload, poll, and download, streamed with bounded memory
- **Multilingual glossaries** (v3)
- **Write / rephrase**, style rules, and translation-memory listing
- **Languages and usage** lookup
- **Free/Pro endpoint auto-detection**, automatic retries with full-jitter
  backoff, a typed error taxonomy, and `context.Context` support throughout
- **Zero third-party dependencies** — only the Go standard library

Realtime voice, admin endpoints, and the legacy glossary v2 API are out of scope.

## Getting an authentication key

To use this library you need a DeepL API authentication key. To get one, [create
a DeepL account][pro-account]. With a Free account you can translate up to
500,000 characters per month for free. Free API keys carry a `:fx` suffix; the
client auto-detects whether to use the Free (`api-free.deepl.com`) or Pro
(`api.deepl.com`) endpoint from the key.

## Installation

```bash
go get github.com/DeepLcom/deepl-go
```

Minimum supported Go version: **1.23**.

## Usage

### Translating text

```go
package main

import (
	"context"
	"fmt"
	"log"

	deepl "github.com/DeepLcom/deepl-go"
)

func main() {
	client, err := deepl.New("your-key:fx") // :fx => Free endpoint
	if err != nil {
		log.Fatal(err)
	}

	results, err := client.TranslateText(context.Background(), []string{"Hello, world!"}, "DE")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(results[0].Text)               // "Hallo, Welt!"
	fmt.Println(results[0].DetectedSourceLang) // "EN"
}
```

Optional translate parameters are functional options:

```go
results, err := client.TranslateText(ctx, []string{"Hello"}, "DE",
	deepl.WithSourceLang("EN"),
	deepl.WithFormality(deepl.FormalityMore),
	deepl.WithGlossaryID(glossaryID),
)
```

### Languages and usage

```go
targets, err := client.GetTargetLanguages(ctx)
for _, lang := range targets {
	fmt.Printf("%s (%s) formality=%v\n", lang.Code, lang.Name, lang.SupportsFormality)
}

usage, err := client.GetUsage(ctx)
if usage.AnyLimitReached() {
	log.Println("a usage limit has been reached this billing period")
}
```

### Improving text (write/rephrase)

```go
improved, err := client.RephraseText(ctx, []string{"How are you?"},
	deepl.WithRephraseTargetLang("EN-US"),
	deepl.WithWritingStyle(deepl.WritingStyleBusiness), // or deepl.WithTone(deepl.ToneConfident)
)
fmt.Println(improved[0].Text)
```

### Glossaries

Glossaries are multilingual (v3): one glossary holds a dictionary per language
direction, each supplied as TSV or CSV.

```go
glossary, err := client.CreateGlossary(ctx, "My Glossary", []deepl.GlossaryDictionary{{
	SourceLang:    "en",
	TargetLang:    "de",
	Entries:       "Hello\tGuten Tag",
	EntriesFormat: deepl.EntriesFormatTSV,
}})

entries, err := client.GetGlossaryEntries(ctx, glossary.GlossaryID, "en", "de")
fmt.Println(entries.Entries)

err = client.DeleteGlossary(ctx, glossary.GlossaryID)
```

### Document translation

```go
status, err := client.TranslateDocumentFromFile(ctx, "input.docx", "output.docx", "DE")
if err != nil {
	var docErr *deepl.DocumentError
	if errors.As(err, &docErr) {
		// docErr.Handle is retained so the (already-billed) result can be
		// re-downloaded without re-uploading.
	}
	log.Fatal(err)
}
fmt.Println(status.Status) // deepl.DocStatusDone
```

### Errors

All operations return a typed error. The parameterless categories are sentinels
matched with `errors.Is`; the data-carrying ones are matched with `errors.As`:

| Error | Meaning |
|---|---|
| `deepl.ErrAuth` | 403 — auth key rejected |
| `deepl.ErrTooManyRequests` | 429 — rate limited |
| `deepl.ErrQuota` | 456 — character quota exhausted |
| `*deepl.APIError` | any other non-success status (`Status`, `Body`) |
| `*deepl.NetworkError` | transport-level failure |
| `*deepl.DecodeError` | the response body could not be decoded |
| `*deepl.DocumentError` | document translation failed; `Handle` retained for recovery |
| `*deepl.ConfigError` | invalid client configuration |

```go
results, err := client.TranslateText(ctx, []string{"Hello"}, "DE")
switch {
case errors.Is(err, deepl.ErrQuota):
	// handle quota exhaustion
case err != nil:
	var apiErr *deepl.APIError
	if errors.As(err, &apiErr) {
		log.Printf("status %d: %s", apiErr.Status, apiErr.Body)
	}
}
```

### Configuration

`New` is the zero-config constructor; functional options expose the knobs:

```go
client, err := deepl.New("your-key:fx",
	deepl.WithTimeout(30*time.Second),
	deepl.WithProxy("http://proxy.internal:8080"),
	deepl.WithUserAgent("my-app/1.0"),
)
```

- **Endpoint** — auto-detected from the `:fx` suffix; override with `WithBaseURL`.
  A non-`https` URL to a non-loopback host is rejected (the auth key would be
  sent in cleartext).
- **User-Agent** — defaults to `deepl-go/<version> (<os>; <arch>)`;
  `WithSendPlatformInfo(false)` drops the suffix, or `WithUserAgent` overrides it.
- **Timeout / proxy** — `WithTimeout`, `WithProxy`. For full control supply your
  own `*http.Client` with `WithHTTPClient`.
- **TLS** — full verification by default; `WithInsecureSkipVerify(true)` disables
  it (testing only) and emits a warning.
- **Retries** — automatic on 429/5xx with full-jitter backoff.

When running examples, export the key rather than inlining it:

```bash
export DEEPL_API_KEY=your-key:fx
go run ./examples/translate
```

## Development

```bash
go build ./...
go test ./...          # hermetic; live tests run only when DEEPL_API_KEY is set
gofmt -l .             # must print nothing
go vet ./...
golangci-lint run
```

This project follows TDD, [Conventional Commits][conv], and [Keep a
Changelog][kac]. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE).

[pro-account]: https://www.deepl.com/pro?utm_source=github&utm_medium=github-go-readme
[conv]: https://www.conventionalcommits.org/
[kac]: https://keepachangelog.com/
