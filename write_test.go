package deepl_test

import (
	"context"
	"errors"
	"testing"

	deepl "github.com/DeepL/deepl-go/v2"
)

const writeOK = `{"improvements":[{"detected_source_language":"en","target_language":"en-US","text":"How are you doing today?"}]}`

const writeTwoOK = `{"improvements":[{"detected_source_language":"en","target_language":"en-US","text":"First."},` +
	`{"detected_source_language":"en","target_language":"en-US","text":"Second."}]}`

// writeCall calls the single-text method of one write endpoint.
type writeCall struct {
	name   string
	path   string
	single func(c *deepl.Client, text, targetLang string) (deepl.WriteResult, error)
	list   func(c *deepl.Client, texts []string, targetLang string) ([]deepl.WriteResult, error)
}

var writeCalls = []writeCall{
	{"rephrase", "/v2/write/rephrase",
		func(c *deepl.Client, text, lang string) (deepl.WriteResult, error) {
			return c.RephraseText(context.Background(), text, &deepl.RephraseTextOptions{TargetLang: lang})
		},
		func(c *deepl.Client, texts []string, lang string) ([]deepl.WriteResult, error) {
			return c.RephraseTexts(context.Background(), texts, &deepl.RephraseTextOptions{TargetLang: lang})
		}},
	{"correct", "/v2/write/correct",
		func(c *deepl.Client, text, lang string) (deepl.WriteResult, error) {
			return c.CorrectText(context.Background(), text, &deepl.CorrectTextOptions{TargetLang: lang})
		},
		func(c *deepl.Client, texts []string, lang string) ([]deepl.WriteResult, error) {
			return c.CorrectTexts(context.Background(), texts, &deepl.CorrectTextOptions{TargetLang: lang})
		}},
}

func TestWriteText(t *testing.T) {
	for _, wc := range writeCalls {
		t.Run(wc.name, func(t *testing.T) {
			s := newStub(t, ok(writeOK))
			out, err := wc.single(s.client(), "How are you?", "en-US")
			if err != nil {
				t.Fatal(err)
			}
			want := deepl.WriteResult{Text: "How are you doing today?", DetectedSourceLang: "en", TargetLang: "en-US"}
			if out != want {
				t.Fatalf("got %+v, want %+v", out, want)
			}
			r := s.only()
			assertRequest(t, r, "POST", wc.path, "", `{"text":["How are you?"],"target_lang":"en-US"}`)
			if ct := r.Header.Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", ct)
			}
		})
	}
}

// TestWriteTextWithoutTargetLang: targetLang "" sends no target_lang, and an
// absent response field stays empty.
func TestWriteTextWithoutTargetLang(t *testing.T) {
	for _, wc := range writeCalls {
		t.Run(wc.name, func(t *testing.T) {
			s := newStub(t, ok(`{"improvements":[{"text":"Hi."}]}`))
			out, err := wc.single(s.client(), "hi", "")
			if err != nil {
				t.Fatal(err)
			}
			if out != (deepl.WriteResult{Text: "Hi."}) {
				t.Fatalf("got %+v", out)
			}
			assertRequest(t, s.only(), "POST", wc.path, "", `{"text":["hi"]}`)
		})
	}
}

func TestWriteTexts(t *testing.T) {
	for _, wc := range writeCalls {
		t.Run(wc.name, func(t *testing.T) {
			s := newStub(t, ok(writeTwoOK))
			out, err := wc.list(s.client(), []string{"first", "second"}, "en-US")
			if err != nil {
				t.Fatal(err)
			}
			if len(out) != 2 || out[0].Text != "First." || out[1].Text != "Second." || out[1].TargetLang != "en-US" {
				t.Fatalf("got %+v", out)
			}
			assertRequest(t, s.only(), "POST", wc.path, "", `{"text":["first","second"],"target_lang":"en-US"}`)
		})
	}
}

func TestWriteFewerResultsThanTexts(t *testing.T) {
	for _, wc := range writeCalls {
		t.Run(wc.name, func(t *testing.T) {
			s := newStub(t, ok(writeOK))
			_, err := wc.list(s.client(), []string{"first", "second"}, "")
			var de *deepl.Error
			if !errors.As(err, &de) {
				t.Fatalf("got %v, want *deepl.Error", err)
			}
		})
		t.Run(wc.name+"_single", func(t *testing.T) {
			s := newStub(t, ok(`{"improvements":[]}`))
			_, err := wc.single(s.client(), "first", "")
			var de *deepl.Error
			if !errors.As(err, &de) {
				t.Fatalf("got %v, want *deepl.Error", err)
			}
		})
	}
}

func TestWriteMoreResultsThanTexts(t *testing.T) {
	for _, wc := range writeCalls {
		t.Run(wc.name, func(t *testing.T) {
			s := newStub(t, ok(writeTwoOK))
			_, err := wc.list(s.client(), []string{"first"}, "")
			var de *deepl.Error
			if !errors.As(err, &de) {
				t.Fatalf("got %v, want *deepl.Error", err)
			}
		})
	}
}

func TestWriteEmptyListArgumentError(t *testing.T) {
	for _, wc := range writeCalls {
		t.Run(wc.name, func(t *testing.T) {
			s := newStub(t, ok(writeOK))
			_, err := wc.list(s.client(), nil, "")
			var ae *deepl.ArgumentError
			if !errors.As(err, &ae) || s.count() != 0 {
				t.Fatalf("got %v after %d requests, want *ArgumentError before any request", err, s.count())
			}
		})
	}
}

func TestWriteEmptyTextArgumentError(t *testing.T) {
	for _, wc := range writeCalls {
		for name, call := range map[string]func(c *deepl.Client) error{
			"single": func(c *deepl.Client) error { _, err := wc.single(c, "", ""); return err },
			"list":   func(c *deepl.Client) error { _, err := wc.list(c, []string{"hi", ""}, ""); return err },
		} {
			t.Run(wc.name+"_"+name, func(t *testing.T) {
				s := newStub(t, ok(writeOK))
				err := call(s.client())
				var ae *deepl.ArgumentError
				if !errors.As(err, &ae) {
					t.Fatalf("got %v, want *ArgumentError", err)
				}
				if s.count() != 0 {
					t.Errorf("an argument error must come before any request, got %d", s.count())
				}
			})
		}
	}
}

func TestRephraseTextOptions(t *testing.T) {
	cases := []struct {
		name string
		opts deepl.RephraseTextOptions
		body string
	}{
		{"writing_style", deepl.RephraseTextOptions{WritingStyle: deepl.WritingStyleBusiness},
			`{"text":["hi"],"writing_style":"business"}`},
		{"tone", deepl.RephraseTextOptions{Tone: deepl.WritingToneConfident},
			`{"text":["hi"],"tone":"confident"}`},
		// The API, not the SDK, decides whether style and tone can be combined.
		{"writing_style_and_tone", deepl.RephraseTextOptions{WritingStyle: deepl.WritingStyleBusiness, Tone: deepl.WritingToneConfident},
			`{"text":["hi"],"writing_style":"business","tone":"confident"}`},
		{"open_enums", deepl.RephraseTextOptions{WritingStyle: deepl.WritingStyle("poetic"), Tone: deepl.WritingTone("calm")},
			`{"text":["hi"],"writing_style":"poetic","tone":"calm"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(writeOK))
			opts := tc.opts
			if _, err := s.client().RephraseText(context.Background(), "hi", &opts); err != nil {
				t.Fatal(err)
			}
			assertRequest(t, s.only(), "POST", "/v2/write/rephrase", "", tc.body)
		})
	}
}

func TestCorrectTextExtraBodyParameters(t *testing.T) {
	s := newStub(t, ok(writeOK))
	if _, err := s.client().CorrectText(context.Background(), "hi", &deepl.CorrectTextOptions{TargetLang: "en-US"},
		deepl.WithExtraBodyParameters(map[string]any{"target_lang": "en-GB", "beta": true})); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "POST", "/v2/write/correct", "", `{"text":["hi"],"target_lang":"en-GB","beta":true}`)
}
