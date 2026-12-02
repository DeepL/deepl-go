package deepl_test

import (
	"context"
	"testing"

	deepl "github.com/DeepL/deepl-go/v2"
)

func TestLiveUsage(t *testing.T) {
	u, err := liveClient(t).GetUsage(context.Background())
	if err != nil {
		t.Fatalf("live usage: %v", err)
	}
	if u.Character == nil {
		t.Fatalf("got %+v, want character usage", u)
	}
}

func TestLiveLanguageResources(t *testing.T) {
	ctx := context.Background()
	c := liveClient(t)
	resources, err := c.ListLanguageResources(ctx, nil)
	if err != nil {
		t.Fatalf("live language resources: %v", err)
	}
	found := false
	for _, r := range resources {
		found = found || r.Name == deepl.LanguageResourceNameTranslateText
	}
	if !found {
		t.Fatalf("got %+v, want translate_text", resources)
	}
	langs, err := c.ListLanguagesForResource(ctx, deepl.LanguageResourceNameTranslateText,
		&deepl.ListLanguagesForResourceOptions{Include: []deepl.LanguageInclude{deepl.LanguageIncludeBeta}})
	if err != nil {
		t.Fatalf("live languages for resource: %v", err)
	}
	if len(langs) == 0 || langs[0].Code == "" || langs[0].Name == "" || langs[0].Status == "" {
		t.Fatalf("got %+v", langs)
	}
}
