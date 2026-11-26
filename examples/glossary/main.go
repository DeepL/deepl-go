// Command glossary demonstrates creating, using, and deleting a glossary.
//
//	export DEEPL_AUTH_KEY=your-key:fx
//	go run ./examples/glossary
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
	ctx := context.Background()

	glossary, err := client.CreateGlossary(ctx, "Example Glossary", []deepl.GlossaryDictionary{{
		SourceLang:    "en",
		TargetLang:    "de",
		Entries:       "Hello\tGuten Tag",
		EntriesFormat: deepl.EntriesFormatTSV,
	}})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("created glossary:", glossary.GlossaryID)

	entries, err := client.GetGlossaryEntries(ctx, glossary.GlossaryID, "en", "de")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("entries:", entries.Entries)

	if err := client.DeleteGlossary(ctx, glossary.GlossaryID); err != nil {
		log.Fatal(err)
	}
	fmt.Println("deleted glossary")
}
