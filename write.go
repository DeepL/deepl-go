package deepl

import (
	"context"
	"net/http"
)

// rephraseRequest is the wire body of POST /v2/write/rephrase. WritingStyle and
// Tone are mutually exclusive (validated in RephraseText).
type rephraseRequest struct {
	Text         []string      `json:"text"`
	TargetLang   *string       `json:"target_lang,omitempty"`
	WritingStyle *WritingStyle `json:"writing_style,omitempty"`
	Tone         *Tone         `json:"tone,omitempty"`
}

// RephraseOption configures a [Client.RephraseText] call.
type RephraseOption func(*rephraseRequest)

// WithRephraseTargetLang sets the target language to rephrase into (otherwise
// the source language is kept).
func WithRephraseTargetLang(lang string) RephraseOption {
	return func(r *rephraseRequest) { r.TargetLang = &lang }
}

// WithWritingStyle sets the writing style. Mutually exclusive with [WithTone];
// setting both is a configuration error at send time.
func WithWritingStyle(s WritingStyle) RephraseOption {
	return func(r *rephraseRequest) { r.WritingStyle = &s }
}

// WithTone sets the tone. Mutually exclusive with [WithWritingStyle]; setting
// both is a configuration error at send time.
func WithTone(t Tone) RephraseOption {
	return func(r *rephraseRequest) { r.Tone = &t }
}

// RephraseText improves texts in place ("write"/rephrase). WritingStyle and Tone
// are mutually exclusive; supplying both returns an [*ArgumentError] without making
// a request. It is retried on 429/5xx (rephrasing is idempotent).
func (c *Client) RephraseText(ctx context.Context, texts []string, opts ...RephraseOption) ([]WriteResult, error) {
	req := rephraseRequest{Text: texts}
	for _, opt := range opts {
		opt(&req)
	}
	if req.WritingStyle != nil && req.Tone != nil {
		return nil, newArgumentError("writing_style and tone are mutually exclusive; set at most one")
	}
	var resp rephraseResponse
	if err := c.sendJSON(ctx, http.MethodPost, "/v2/write/rephrase", req, nil, false, &resp); err != nil {
		return nil, err
	}
	return resp.Improvements, nil
}
