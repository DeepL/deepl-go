package deepl

import "strings"

// authKey is a DeepL API authentication key.
//
// The underlying string is held in an unexported field with no exported getter,
// so it cannot be read out from another package. Its String and GoString methods
// redact the value, so the key never leaks through fmt verbs (%s, %v, %#v) into
// logs, panic messages, or error output — even when an enclosing value is
// formatted.
type authKey struct {
	raw string
}

func newAuthKey(key string) authKey {
	return authKey{raw: key}
}

// isFree reports whether the key is a DeepL Free-tier key (a ":fx" suffix).
func (k authKey) isFree() bool {
	return strings.HasSuffix(strings.TrimRight(k.raw, " \t\r\n"), ":fx")
}

// headerValue is the Authorization header value ("DeepL-Auth-Key <key>").
func (k authKey) headerValue() string {
	return "DeepL-Auth-Key " + k.raw
}

// String redacts the key.
func (k authKey) String() string { return "<redacted>" }

// GoString redacts the key under the %#v verb.
func (k authKey) GoString() string { return "authKey(<redacted>)" }
