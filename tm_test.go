package deepl_test

import (
	"context"
	"testing"
)

func TestListTranslationMemories(t *testing.T) {
	s := newStub(t, ok(`{"translation_memories":[{"translation_memory_id":"a74d88fb","name":"My TM","source_language":"en","target_languages":["de","fr"],"segment_count":1024}],"total_count":1}`))
	tms, err := s.client().ListTranslationMemories(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(tms) != 1 || tms[0].SegmentCount != 1024 || len(tms[0].TargetLanguages) != 2 || tms[0].SourceLanguage != "en" {
		t.Fatalf("got %+v", tms)
	}
	assertRequest(t, s.only(), "GET", "/v3/translation_memories", "", "")
}
