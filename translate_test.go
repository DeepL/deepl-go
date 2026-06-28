package deepl_test

import (
	"context"
	"errors"
	"testing"

	deepl "github.com/DeepLcom/deepl-go"
)

func TestTranslateBasic(t *testing.T) {
	c := stubClient(t, getFixture(t, "translate_basic"))
	out, err := c.TranslateText(context.Background(), []string{"Hello, world!"}, "DE")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Text != "Hallo, Welt!" || out[0].DetectedSourceLang != "EN" {
		t.Fatalf("got %+v", out)
	}
}

func TestTranslateOptionsSerialize(t *testing.T) {
	ctx := context.Background()
	// Each subtest exercises one fixture: the stub fails the call unless the SDK
	// serialized exactly the pinned request body.
	t.Run("source_lang", func(t *testing.T) {
		c := stubClient(t, getFixture(t, "translate_source_lang"))
		if _, err := c.TranslateText(ctx, []string{"Hello"}, "DE", deepl.WithSourceLang("EN")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("formality_more", func(t *testing.T) {
		c := stubClient(t, getFixture(t, "translate_formality_more"))
		if _, err := c.TranslateText(ctx, []string{"Hello"}, "DE", deepl.WithFormality(deepl.FormalityMore)); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("split_sentences_nonewlines", func(t *testing.T) {
		c := stubClient(t, getFixture(t, "translate_split_sentences_nonewlines"))
		if _, err := c.TranslateText(ctx, []string{"a\nb"}, "DE", deepl.WithSplitSentences(deepl.SplitSentencesNoNewlines)); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("preserve_formatting_and_context", func(t *testing.T) {
		c := stubClient(t, getFixture(t, "translate_preserve_formatting_and_context"))
		if _, err := c.TranslateText(ctx, []string{"Hello"}, "DE",
			deepl.WithPreserveFormatting(true), deepl.WithContext("greeting")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("glossary_and_style", func(t *testing.T) {
		c := stubClient(t, getFixture(t, "translate_glossary_and_style"))
		if _, err := c.TranslateText(ctx, []string{"Hello"}, "DE",
			deepl.WithSourceLang("EN"),
			deepl.WithGlossaryID("def3a26b-3e84-45b3-84ae-0c0aaf3525f7"),
			deepl.WithStyleID("7ff9bfd6-cd85-4190-8503-d6215a321519")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("glossary_ids", func(t *testing.T) {
		c := stubClient(t, getFixture(t, "translate_glossary_ids"))
		if _, err := c.TranslateText(ctx, []string{"Hello"}, "DE",
			deepl.WithSourceLang("EN"),
			deepl.WithGlossaryIDs("def3a26b-3e84-45b3-84ae-0c0aaf3525f7", "a1b2c3d4-0000-0000-0000-000000000000")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("translation_memory", func(t *testing.T) {
		c := stubClient(t, getFixture(t, "translate_translation_memory"))
		if _, err := c.TranslateText(ctx, []string{"Hello"}, "DE",
			deepl.WithTranslationMemoryID("a74d88fb-ed2a-4943-a664-a4512398b994"),
			deepl.WithTranslationMemoryThreshold(80)); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("custom_instructions", func(t *testing.T) {
		c := stubClient(t, getFixture(t, "translate_custom_instructions"))
		if _, err := c.TranslateText(ctx, []string{"Hello"}, "DE",
			deepl.WithCustomInstructions("Use a friendly, diplomatic tone")); err != nil {
			t.Fatal(err)
		}
	})
}

func TestTranslateModelTypeAndBilledCharacters(t *testing.T) {
	c := stubClient(t, getFixture(t, "translate_model_type_billed"))
	out, err := c.TranslateText(context.Background(), []string{"Hello"}, "DE",
		deepl.WithModelType(deepl.ModelPreferQualityOptimized),
		deepl.WithShowBilledCharacters(true))
	if err != nil {
		t.Fatal(err)
	}
	if out[0].BilledCharacters == nil || *out[0].BilledCharacters != 5 {
		t.Errorf("billed_characters = %v, want 5", out[0].BilledCharacters)
	}
	if out[0].ModelTypeUsed == nil || *out[0].ModelTypeUsed != deepl.ModelQualityOptimized {
		t.Errorf("model_type_used = %v, want quality_optimized", out[0].ModelTypeUsed)
	}
}

func TestTranslateTagHandlingXML(t *testing.T) {
	c := stubClient(t, getFixture(t, "translate_tag_handling_xml"))
	out, err := c.TranslateText(context.Background(), []string{"<p>Hello</p>"}, "DE",
		deepl.WithTagHandling(deepl.TagHandlingXML),
		deepl.WithOutlineDetection(false),
		deepl.WithSplittingTags("p"),
		deepl.WithNonSplittingTags("b"),
		deepl.WithIgnoreTags("code"))
	if err != nil {
		t.Fatal(err)
	}
	if out[0].TagHandlingVersion == nil || *out[0].TagHandlingVersion != deepl.TagHandlingV2 {
		t.Errorf("tag_handling_version = %v, want v2", out[0].TagHandlingVersion)
	}
}

func TestTranslateTagHandlingVersion(t *testing.T) {
	c := stubClient(t, getFixture(t, "translate_tag_handling_version"))
	if _, err := c.TranslateText(context.Background(), []string{"<b>Hello</b>"}, "DE",
		deepl.WithTagHandling(deepl.TagHandlingHTML),
		deepl.WithTagHandlingVersion(deepl.TagHandlingV2)); err != nil {
		t.Fatal(err)
	}
}

func TestTranslateMultiText(t *testing.T) {
	c := stubClient(t, getFixture(t, "translate_multi_text"))
	out, err := c.TranslateText(context.Background(), []string{"Hello", "World"}, "DE")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Text != "Hallo" || out[1].Text != "Welt" {
		t.Fatalf("got %+v", out)
	}
}

func TestTranslateRetrySequences(t *testing.T) {
	for _, name := range []string{"retry_429_then_success", "retry_503_then_success"} {
		t.Run(name, func(t *testing.T) {
			c := stubClient(t, getFixture(t, name))
			out, err := c.TranslateText(context.Background(), []string{"Hello"}, "DE")
			if err != nil {
				t.Fatal(err)
			}
			if out[0].Text != "Hallo" {
				t.Fatalf("got %+v", out)
			}
		})
	}
}

func TestTranslateRetryExhausted(t *testing.T) {
	c := stubClient(t, getFixture(t, "retry_exhausted"))
	_, err := c.TranslateText(context.Background(), []string{"Hello"}, "DE")
	if !errors.Is(err, deepl.ErrTooManyRequests) {
		t.Fatalf("retry exhausted → %v, want ErrTooManyRequests", err)
	}
}
