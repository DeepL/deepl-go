// Package deepl is a Go client for the [DeepL API].
//
// Create a [Client] with [New]; it auto-detects the Free vs Pro endpoint from
// the auth key (a ":fx" suffix denotes a Free-tier key). Every network method
// takes a [context.Context] and returns a typed value and an error.
//
//	client, err := deepl.New("your-key:fx")
//	if err != nil {
//		log.Fatal(err)
//	}
//	results, err := client.TranslateText(ctx, []string{"Hello, world!"}, "DE")
//	if err != nil {
//		log.Fatal(err)
//	}
//	fmt.Println(results[0].Text) // "Hallo, Welt!"
//
// # Errors
//
// Failures map to a typed taxonomy. Match the parameterless categories with
// [errors.Is] ([ErrAuth], [ErrTooManyRequests], [ErrQuota]) and the data-carrying
// ones with [errors.As] ([APIError], [NetworkError], [DecodeError],
// [DocumentError], [ConfigError]).
//
// # Retries
//
// Requests are retried automatically on 429 and 5xx with full-jitter exponential
// backoff, honoring Retry-After. Non-idempotent calls — document upload and
// resource-creating POSTs — are never retried.
//
// In scope: text translation, languages, usage, glossary language pairs,
// document translation, glossaries v3, write/rephrase, style rules v3 (with
// custom instructions), and translation-memory listing.
//
// [DeepL API]: https://developers.deepl.com
package deepl
