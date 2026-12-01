// Command document demonstrates translating a document file.
//
//	export DEEPL_AUTH_KEY=your-key:fx
//	go run ./examples/document input.docx output.docx DE
//
// DEEPL_SERVER_URL, if set, overrides the server URL.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

func main() {
	key := os.Getenv("DEEPL_AUTH_KEY")
	if key == "" {
		log.Fatal("set DEEPL_AUTH_KEY in the environment")
	}
	if len(os.Args) != 4 {
		log.Fatal("usage: document <input path> <output path> <target language>")
	}
	inputPath, outputPath, targetLang := os.Args[1], os.Args[2], os.Args[3]

	var opts []deepl.ClientOption
	if u := os.Getenv("DEEPL_SERVER_URL"); u != "" {
		opts = append(opts, deepl.WithServerURL(u))
	}
	client, err := deepl.New(key, opts...)
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	status, err := client.TranslateDocument(ctx, inputPath, outputPath, "", targetLang, nil)
	if err != nil {
		var docErr *deepl.DocumentTranslationError
		if errors.As(err, &docErr) {
			// The upload succeeded: the handle can resume the wait and download.
			log.Fatalf("document %s: %v", docErr.Handle.ID, err)
		}
		log.Fatal(err)
	}
	fmt.Println("translated to", outputPath)
	if status.BilledCharacters != nil {
		fmt.Println("billed characters:", *status.BilledCharacters)
	}
}
