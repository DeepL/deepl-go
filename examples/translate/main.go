// Command translate demonstrates basic text translation.
//
// Run it with the key exported in the environment (not inline, which would
// expose it via the process environment on shared hosts):
//
//	export DEEPL_AUTH_KEY=your-key:fx
//	go run ./examples/translate
//
// DEEPL_SERVER_URL, if set, overrides the server URL.
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	deepl "github.com/DeepL/deepl-go/v2"
)

func main() {
	key := os.Getenv("DEEPL_AUTH_KEY")
	if key == "" {
		log.Fatal("set DEEPL_AUTH_KEY in the environment")
	}

	var opts []deepl.ClientOption
	if u := os.Getenv("DEEPL_SERVER_URL"); u != "" {
		opts = append(opts, deepl.WithServerURL(u))
	}
	client, err := deepl.New(key, opts...)
	if err != nil {
		log.Fatal(err)
	}

	result, err := client.TranslateText(context.Background(), "Hello, world!", "DE",
		&deepl.TranslateTextOptions{Formality: deepl.FormalityMore})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s (detected %s, %d characters billed)\n",
		result.Text, result.DetectedSourceLang, result.BilledCharacters)
}
