package deepl

import (
	"fmt"
	"strings"
	"testing"
)

func TestAuthKeyRedactsInAllFmtVerbs(t *testing.T) {
	c, err := New("super-secret-key:fx")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		fmt.Sprintf("key=%s", c.authKey),
		fmt.Sprintf("%v", c.authKey),
		fmt.Sprintf("%#v", c.authKey),
		fmt.Sprintf("%+v", struct{ K authKey }{c.authKey}),
	} {
		if strings.Contains(s, "super-secret") {
			t.Fatalf("formatted auth key leaked the secret: %q", s)
		}
	}
}
