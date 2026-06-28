package deepl_test

import (
	"context"
	"errors"
	"net"
	"testing"

	deepl "github.com/DeepLcom/deepl-go"
)

func TestGetSourceLanguages(t *testing.T) {
	c := stubClient(t, getFixture(t, "languages_source"))
	langs, err := c.GetSourceLanguages(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(langs) != 2 || langs[0].Code != "EN" || langs[0].SupportsFormality {
		t.Fatalf("got %+v", langs)
	}
}

func TestGetTargetLanguages(t *testing.T) {
	c := stubClient(t, getFixture(t, "languages_target"))
	langs, err := c.GetTargetLanguages(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(langs) != 2 || !langs[0].SupportsFormality {
		t.Fatalf("got %+v", langs)
	}
}

func TestGetUsage(t *testing.T) {
	c := stubClient(t, getFixture(t, "usage"))
	u, err := c.GetUsage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if u.Character == nil || !u.Character.LimitReached() {
		t.Errorf("character usage = %+v, want limit reached", u.Character)
	}
	if !u.AnyLimitReached() {
		t.Error("AnyLimitReached() = false, want true")
	}
	if u.Document == nil || u.Document.LimitReached() {
		t.Errorf("document usage = %+v, want present and under limit", u.Document)
	}
}

func TestGetGlossaryLanguagePairs(t *testing.T) {
	c := stubClient(t, getFixture(t, "glossary_language_pairs"))
	pairs, err := c.GetGlossaryLanguagePairs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(pairs) != 2 || pairs[0].SourceLang != "en" || pairs[0].TargetLang != "de" {
		t.Fatalf("got %+v", pairs)
	}
}

func TestErrorFixturesMapToCategories(t *testing.T) {
	ctx := context.Background()
	t.Run("auth", func(t *testing.T) {
		c := stubClient(t, getFixture(t, "error_auth"))
		if _, err := c.GetUsage(ctx); !errors.Is(err, deepl.ErrAuth) {
			t.Fatalf("got %v, want ErrAuth", err)
		}
	})
	t.Run("too_many_requests", func(t *testing.T) {
		c := stubClient(t, getFixture(t, "error_too_many_requests"))
		if _, err := c.GetUsage(ctx); !errors.Is(err, deepl.ErrTooManyRequests) {
			t.Fatalf("got %v, want ErrTooManyRequests", err)
		}
	})
	t.Run("quota", func(t *testing.T) {
		c := stubClient(t, getFixture(t, "error_quota"))
		if _, err := c.GetUsage(ctx); !errors.Is(err, deepl.ErrQuota) {
			t.Fatalf("got %v, want ErrQuota", err)
		}
	})
	t.Run("api", func(t *testing.T) {
		c := stubClient(t, getFixture(t, "error_api"))
		_, err := c.GetUsage(ctx)
		var apiErr *deepl.APIError
		if !errors.As(err, &apiErr) || apiErr.Status != 400 {
			t.Fatalf("got %v, want *APIError{Status:400}", err)
		}
	})
	t.Run("network", func(t *testing.T) {
		// Induce a transport failure: point the client at a closed loopback port
		// (the network fixture carries no replayable response).
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := ln.Addr().String()
		_ = ln.Close()

		c, err := deepl.New(testAuthKey, deepl.WithBaseURL("http://"+addr))
		if err != nil {
			t.Fatal(err)
		}
		c.DisableRetrySleepForTest()
		_, err = c.GetUsage(ctx)
		var ne *deepl.NetworkError
		if !errors.As(err, &ne) {
			t.Fatalf("got %v, want *NetworkError", err)
		}
	})
}
