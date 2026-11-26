// Command rephrase demonstrates the write/rephrase endpoint.
//
//	export DEEPL_AUTH_KEY=your-key:fx
//	go run ./examples/rephrase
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

	improved, err := client.RephraseText(context.Background(),
		[]string{"This is a sentence that could be written more clearly."},
		deepl.WithWritingStyle(deepl.WritingStyleBusiness),
	)
	if err != nil {
		log.Fatal(err)
	}
	for _, r := range improved {
		fmt.Println(r.Text)
	}
}
