// Command glossary demonstrates creating, using, and deleting a glossary.
//
//	export DEEPL_AUTH_KEY=your-key:fx
//	go run ./examples/glossary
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
	ctx := context.Background()

	glossary, err := client.CreateMultilingualGlossary(ctx, "Example Glossary",
		[]deepl.GlossaryDictionaryEntries{{
			SourceLang: "en",
			TargetLang: "de",
			Entries:    deepl.GlossaryEntries{"Hello": "Guten Tag"},
		}}, nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("created glossary:", glossary.ID)

	glossary, err = client.UpdateMultilingualGlossaryDictionary(ctx, glossary.ID,
		deepl.GlossaryDictionaryEntries{
			SourceLang: "en",
			TargetLang: "de",
			Entries:    deepl.GlossaryEntries{"Goodbye": "Tschüss"},
		}, nil)
	if err != nil {
		log.Fatal(err)
	}

	dict, err := client.GetMultilingualGlossaryDictionaryEntries(ctx, glossary.ID, "en", "de")
	if err != nil {
		log.Fatal(err)
	}
	for source, target := range dict.Entries {
		fmt.Printf("%s -> %s\n", source, target)
	}

	if err := client.DeleteMultilingualGlossary(ctx, glossary.ID); err != nil {
		log.Fatal(err)
	}
	fmt.Println("deleted glossary")
}
