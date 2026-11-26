// Command translate demonstrates basic text translation.
//
// Run it with the key exported in the environment (not inline, which would
// expose it via the process environment on shared hosts):
//
//	export DEEPL_AUTH_KEY=your-key:fx
//	go run ./examples/translate
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	deepl "github.com/DeepLcom/deepl-go"
)

func main() {
	key := os.Getenv("DEEPL_AUTH_KEY")
	if key == "" {
		log.Fatal("set DEEPL_AUTH_KEY in the environment")
	}

	client, err := deepl.New(key)
	if err != nil {
		log.Fatal(err)
	}

	results, err := client.TranslateText(context.Background(),
		[]string{"Hello, world!"}, "DE",
		deepl.WithFormality(deepl.FormalityMore),
	)
	if err != nil {
		log.Fatal(err)
	}
	for _, r := range results {
		fmt.Printf("%s (detected %s)\n", r.Text, r.DetectedSourceLang)
	}
}
