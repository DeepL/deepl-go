package deepl_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

func ExampleNew() {
	client, err := deepl.New(os.Getenv("DEEPL_AUTH_KEY"),
		deepl.WithRequestTimeout(20*time.Second),
		deepl.WithAppInfo("my-app", "1.2.0"),
	)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(client != nil)
}

func ExampleClient_TranslateText() {
	client, err := deepl.New(os.Getenv("DEEPL_AUTH_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	result, err := client.TranslateText(context.Background(), "Hello, world!", "DE",
		&deepl.TranslateTextOptions{SourceLang: "EN", Formality: deepl.FormalityMore})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.Text, result.DetectedSourceLang, result.BilledCharacters)
}

func ExampleClient_TranslateTexts() {
	client, err := deepl.New(os.Getenv("DEEPL_AUTH_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	results, err := client.TranslateTexts(context.Background(), []string{"Hello", "World"}, "DE", nil)
	if err != nil {
		log.Fatal(err)
	}
	for _, r := range results {
		fmt.Println(r.Text)
	}
}

func ExampleClient_ListTargetLanguages() {
	client, err := deepl.New(os.Getenv("DEEPL_AUTH_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	targets, err := client.ListTargetLanguages(context.Background(), nil)
	if err != nil {
		log.Fatal(err)
	}
	for _, lang := range targets {
		fmt.Println(lang.Code, lang.Name)
	}
}

func ExampleClient_GetUsage() {
	client, err := deepl.New(os.Getenv("DEEPL_AUTH_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	usage, err := client.GetUsage(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	if c := usage.Character; c != nil {
		fmt.Printf("characters: %d of %d\n", c.Count, c.Limit)
	}
}

func ExampleClient_RephraseText() {
	client, err := deepl.New(os.Getenv("DEEPL_AUTH_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	improved, err := client.RephraseText(context.Background(), "How are you?",
		&deepl.RephraseTextOptions{TargetLang: "en-US", WritingStyle: deepl.WritingStyleBusiness})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(improved.Text)
}

func ExampleClient_CorrectText() {
	client, err := deepl.New(os.Getenv("DEEPL_AUTH_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	corrected, err := client.CorrectText(context.Background(), "this is a example", nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(corrected.Text)
}

func ExampleClient_CreateGlossary() {
	client, err := deepl.New(os.Getenv("DEEPL_AUTH_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	glossary, err := client.CreateGlossary(ctx, "My Glossary",
		[]deepl.GlossaryDictionaryEntries{{
			SourceLang: "en",
			TargetLang: "de",
			Entries:    deepl.GlossaryEntries{"Hello": "Guten Tag"},
		}}, nil)
	if err != nil {
		log.Fatal(err)
	}

	result, err := client.TranslateText(ctx, "Hello", "DE",
		&deepl.TranslateTextOptions{SourceLang: "EN", Customizations: &deepl.TranslationCustomizations{
			GlossaryIDs: []deepl.GlossaryID{glossary.ID},
		}})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.Text)

	if err := client.DeleteGlossary(ctx, glossary.ID); err != nil {
		log.Fatal(err)
	}
}

func ExampleClient_TranslateDocument() {
	client, err := deepl.New(os.Getenv("DEEPL_AUTH_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	in, err := os.Open("input.docx")
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create("output.docx")
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = out.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	status, err := client.TranslateDocument(ctx, in, "input.docx", out, "DE", nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("billed characters:", status.BilledCharacters)
}

func ExampleClient_TranslateDocumentFile() {
	client, err := deepl.New(os.Getenv("DEEPL_AUTH_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	_, err = client.TranslateDocumentFile(ctx, "input.docx", "output.docx", "DE", nil)
	var docErr *deepl.DocumentTranslationError
	if errors.As(err, &docErr) {
		// The document was uploaded and billed: resume without uploading again.
		ctx, cancel = context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		if _, err = client.WaitForDocument(ctx, docErr.Handle); err == nil {
			err = client.DownloadDocumentFile(ctx, docErr.Handle, "output.docx")
		}
	}
	if err != nil {
		log.Fatal(err)
	}
}

func Example_errorHandling() {
	client, err := deepl.New(os.Getenv("DEEPL_AUTH_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	_, err = client.TranslateText(context.Background(), "Hello", "DE", nil)
	var deeplErr *deepl.Error
	var argErr *deepl.ArgumentError
	switch {
	case errors.Is(err, deepl.ErrQuotaExceeded):
		fmt.Println("quota exhausted")
	case errors.Is(err, context.DeadlineExceeded):
		fmt.Println("ctx expired, or one attempt timed out: check ctx.Err()")
	case errors.As(err, &deeplErr):
		fmt.Printf("status %d, retry may help: %v: %s\n",
			deeplErr.StatusCode, deeplErr.ShouldRetry, deeplErr.Message)
	case errors.As(err, &argErr):
		fmt.Println("invalid argument:", argErr.Message)
	}
}

func Example_requestOptions() {
	client, err := deepl.New(os.Getenv("DEEPL_AUTH_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	result, err := client.TranslateText(context.Background(), "Hello", "DE", nil,
		deepl.WithRequestTimeout(30*time.Second),
		deepl.WithMaxRetries(0),
		deepl.WithHeaders(map[string]string{"X-Trace-Id": "abc"}),
		deepl.WithExtraBodyParameters(map[string]any{"enable_beta_languages": true}),
	)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.Text)
}

func ExampleNewAdminClient() {
	admin, err := deepl.NewAdminClient(os.Getenv("DEEPL_ADMIN_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	keys, err := admin.ListDeveloperKeys(context.Background(), nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(len(keys))
}

func ExampleWithExtraBodyParameters() {
	client, err := deepl.New(os.Getenv("DEEPL_AUTH_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	result, err := client.TranslateText(context.Background(), "Hello", "DE", nil,
		deepl.WithExtraBodyParameters(map[string]any{"enable_beta_languages": true}))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.Text)
}

func ExampleClient_ImportTranslationMemoryFile() {
	client, err := deepl.New(os.Getenv("DEEPL_AUTH_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	job, err := client.ImportTranslationMemoryFile(ctx, "legal.tmx",
		&deepl.ImportTranslationMemoryOptions{DisplayName: "Legal"})
	if err != nil {
		var jobErr *deepl.TranslationMemoryJobError
		if errors.As(err, &jobErr) {
			// The job exists: resume with client.WaitForTranslationMemoryJob.
			log.Fatalf("job %s: %v", jobErr.JobID, err)
		}
		log.Fatal(err)
	}
	fmt.Println(job.TranslationMemoryID)
}

func ExampleClient_ImportExampleDocumentFile() {
	client, err := deepl.New(os.Getenv("DEEPL_AUTH_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	job, err := client.ImportExampleDocumentFile(ctx, "newsletter.docx",
		&deepl.ImportExampleDocumentOptions{DisplayName: "Member newsletter"})
	if err != nil {
		var jobErr *deepl.ExampleDocumentJobError
		if errors.As(err, &jobErr) {
			// The job exists: resume with client.WaitForExampleDocumentJob.
			log.Fatalf("job %s: %v", jobErr.JobID, err)
		}
		log.Fatal(err)
	}
	doc, err := client.GetExampleDocument(ctx, job.ExampleDocumentID)
	if err != nil {
		log.Fatal(err)
	}
	result, err := client.TranslateText(ctx, "Our next meeting is on Friday.", doc.SourceLang,
		&deepl.TranslateTextOptions{Customizations: &deepl.TranslationCustomizations{
			ExampleDocumentIDs: []deepl.ExampleDocumentID{doc.ID},
		}})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.Text)
}

func ExampleGlossaryEntries_ToTSV() {
	tsv, err := deepl.GlossaryEntries{"Hello": "Guten Tag", "Bye": "Tschüss"}.ToTSV()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%q\n", tsv)
	// Output: "Bye\tTschüss\nHello\tGuten Tag"
}

func ExampleGlossaryEntriesFromTSV() {
	entries, err := deepl.GlossaryEntriesFromTSV("Hello\tGuten Tag\nBye\tTschüss")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(len(entries), entries["Hello"])
	// Output: 2 Guten Tag
}

func ExampleIsFreeAccountAuthKey() {
	fmt.Println(deepl.IsFreeAccountAuthKey("0000:fx"), deepl.IsFreeAccountAuthKey("0000"))
	// Output: true false
}

func ExampleDocumentHandle_String() {
	handle := deepl.DocumentHandle{ID: "04DE5AD98A02647D83285A36021911C6", Key: "secret"}
	fmt.Println(handle)
	// Output: DocumentHandle{ID:"04DE5AD98A02647D83285A36021911C6", Key:<redacted>}
}

func ExamplePtr() {
	opts := deepl.TranslateTextOptions{
		PreserveFormatting: deepl.Ptr(true),
		Customizations: &deepl.TranslationCustomizations{
			TranslationMemories: []deepl.TranslationMemoryCustomization{
				{TranslationMemoryID: "a74d88fb-ed2a-4943-a664-a4512398b994", Threshold: deepl.Ptr(80)},
			},
		},
	}
	fmt.Println(*opts.PreserveFormatting, *opts.Customizations.TranslationMemories[0].Threshold)
	// Output: true 80
}

func ExampleError() {
	err := &deepl.Error{StatusCode: 404, Message: "glossary not found"}
	fmt.Println(errors.Is(err, deepl.ErrNotFound), errors.Is(err, deepl.ErrQuotaExceeded))
	// Output: true false
}
