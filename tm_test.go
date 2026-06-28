package deepl_test

import (
	"context"
	"testing"
)

func TestListTranslationMemories(t *testing.T) {
	c := stubClient(t, getFixture(t, "translation_memories_list"))
	tms, err := c.ListTranslationMemories(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(tms) != 1 {
		t.Fatalf("got %d translation memories, want 1", len(tms))
	}
	tm := tms[0]
	if tm.SegmentCount != 1024 || len(tm.TargetLanguages) != 2 || tm.SourceLanguage != "en" {
		t.Fatalf("got %+v", tm)
	}
}
