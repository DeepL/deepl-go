package deepl

// authKey is a DeepL API authentication key, already trimmed.
//
// The value is held in an unexported field with no getter, and String and
// GoString redact it, so the key never leaks through fmt verbs (%s, %v, %#v)
// into logs or error output, even when an enclosing value is formatted.
type authKey struct {
	raw string
}

// headerValue is the Authorization header value ("DeepL-Auth-Key <key>").
func (k authKey) headerValue() string {
	return "DeepL-Auth-Key " + k.raw
}

// String redacts the key.
func (k authKey) String() string { return "<redacted>" }

// GoString redacts the key under the %#v verb.
func (k authKey) GoString() string { return "authKey(<redacted>)" }
