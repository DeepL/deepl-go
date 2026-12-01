// Command rephrase demonstrates the write/rephrase endpoint.
//
//	export DEEPL_AUTH_KEY=your-key:fx
//	go run ./examples/rephrase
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

	improved, err := client.RephraseText(context.Background(),
		"This is a sentence that could be written more clearly.", "",
		&deepl.RephraseTextOptions{WritingStyle: deepl.WritingStyleBusiness},
	)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(improved.Text)
}
