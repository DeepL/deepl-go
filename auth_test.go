package deepl

import (
	"fmt"
	"strings"
	"testing"
)

func TestAuthKeyRedactsInAllFmtVerbs(t *testing.T) {
	k := newAuthKey("super-secret-key:fx")
	for _, s := range []string{
		fmt.Sprintf("key=%s", k),
		fmt.Sprintf("key=%v", k),
		fmt.Sprintf("key=%#v", k),
		fmt.Sprintf("key=%+v", k),
	} {
		if strings.Contains(s, "super-secret") {
			t.Fatalf("formatted auth key leaked the secret: %q", s)
		}
		if !strings.Contains(s, "redacted") {
			t.Fatalf("formatted auth key should be redacted, got %q", s)
		}
	}
}

func TestAuthKeyFreeDetection(t *testing.T) {
	cases := map[string]bool{
		"abc-123:fx":   true,
		"abc-123:fx ":  true,
		"abc-123:fx\n": true,
		"abc-123":      false,
		"fx":           false,
		"":             false,
	}
	for key, want := range cases {
		if got := newAuthKey(key).isFree(); got != want {
			t.Errorf("isFree(%q) = %v, want %v", key, got, want)
		}
	}
}

func TestAuthKeyHeaderValue(t *testing.T) {
	if got := newAuthKey("k:fx").headerValue(); got != "DeepL-Auth-Key k:fx" {
		t.Errorf("headerValue() = %q", got)
	}
}
