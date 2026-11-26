package deepl

import (
	"context"
	"fmt"
	"net/http"
)

// RephraseTextOptions are the optional parameters of [Client.RephraseText]
// and [Client.RephraseTexts]. Empty strings are unset and not sent.
type RephraseTextOptions struct {
	// WritingStyle is the desired writing style of the improved text.
	WritingStyle WritingStyle
	// Tone is the desired tone of the improved text. Whether WritingStyle and
	// Tone can be combined is decided by the API.
	Tone WritingTone
	// ExtraBodyParameters are added to the request body last and replace
	// fields with the same key. A nil value is sent as JSON null.
	ExtraBodyParameters map[string]any
}

// CorrectTextOptions are the optional parameters of [Client.CorrectText] and
// [Client.CorrectTexts].
type CorrectTextOptions struct {
	// ExtraBodyParameters are added to the request body last and replace
	// fields with the same key. A nil value is sent as JSON null.
	ExtraBodyParameters map[string]any
}

// writeRequest is the wire body of POST /v2/write/rephrase and
// POST /v2/write/correct. Unset options are omitted.
type writeRequest struct {
	Text         []string     `json:"text"`
	TargetLang   string       `json:"target_lang,omitempty"`
	WritingStyle WritingStyle `json:"writing_style,omitempty"`
	Tone         WritingTone  `json:"tone,omitempty"`
}

// RephraseText improves text, optionally in a writing style or tone.
// targetLang "" keeps the language of the input text. See
// [RephraseTextOptions]; opts may be nil. It returns an [*ArgumentError]
// without sending a request for an empty text.
func (c *Client) RephraseText(ctx context.Context, text string, targetLang string, opts *RephraseTextOptions) (WriteResult, error) {
	results, err := c.RephraseTexts(ctx, []string{text}, targetLang, opts)
	if err != nil {
		return WriteResult{}, err
	}
	return results[0], nil
}

// RephraseTexts improves texts and returns one result per text, in order. It
// works like [Client.RephraseText].
func (c *Client) RephraseTexts(ctx context.Context, texts []string, targetLang string, opts *RephraseTextOptions) ([]WriteResult, error) {
	req := writeRequest{Text: texts, TargetLang: targetLang}
	var extra map[string]any
	if opts != nil {
		req.WritingStyle = opts.WritingStyle
		req.Tone = opts.Tone
		extra = opts.ExtraBodyParameters
	}
	return c.write(ctx, "/v2/write/rephrase", req, extra)
}

// CorrectText fixes spelling and grammar in text without rewriting it for
// style or tone. targetLang "" keeps the language of the input text. See
// [CorrectTextOptions]; opts may be nil. It returns an [*ArgumentError]
// without sending a request for an empty text.
func (c *Client) CorrectText(ctx context.Context, text string, targetLang string, opts *CorrectTextOptions) (WriteResult, error) {
	results, err := c.CorrectTexts(ctx, []string{text}, targetLang, opts)
	if err != nil {
		return WriteResult{}, err
	}
	return results[0], nil
}

// CorrectTexts corrects texts and returns one result per text, in order. It
// works like [Client.CorrectText].
func (c *Client) CorrectTexts(ctx context.Context, texts []string, targetLang string, opts *CorrectTextOptions) ([]WriteResult, error) {
	req := writeRequest{Text: texts, TargetLang: targetLang}
	var extra map[string]any
	if opts != nil {
		extra = opts.ExtraBodyParameters
	}
	return c.write(ctx, "/v2/write/correct", req, extra)
}

// write sends a rephrase or correct request. Both are retried on 429/5xx
// (they create nothing).
func (c *Client) write(ctx context.Context, path string, req writeRequest, extra map[string]any) ([]WriteResult, error) {
	for _, t := range req.Text {
		if t == "" {
			return nil, newArgumentError("text must not be empty")
		}
	}
	var resp writeResponse
	if err := c.sendJSON(ctx, http.MethodPost, path, req, extra, false, &resp); err != nil {
		return nil, err
	}
	if len(resp.Improvements) < len(req.Text) {
		return nil, &Error{Message: fmt.Sprintf("expected %d improvements in the response, received %d",
			len(req.Text), len(resp.Improvements))}
	}
	return resp.Improvements, nil
}
