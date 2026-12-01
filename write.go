package deepl

import (
	"context"
	"fmt"
	"net/http"
)

// WritingStyle is the desired register of a rephrased text (the `writing_style`
// rephrase option).
type WritingStyle string

const (
	// WritingStyleDefault and the constants below are the writing styles the
	// API accepts; the prefer_ variants fall back to the default when the
	// target language does not support the style.
	WritingStyleDefault        WritingStyle = "default"
	WritingStyleSimple         WritingStyle = "simple"
	WritingStyleBusiness       WritingStyle = "business"
	WritingStyleAcademic       WritingStyle = "academic"
	WritingStyleCasual         WritingStyle = "casual"
	WritingStylePreferSimple   WritingStyle = "prefer_simple"
	WritingStylePreferBusiness WritingStyle = "prefer_business"
	WritingStylePreferAcademic WritingStyle = "prefer_academic"
	WritingStylePreferCasual   WritingStyle = "prefer_casual"
)

// WritingTone is the desired tone of a rephrased text (the `tone` rephrase
// option).
type WritingTone string

const (
	// WritingToneDefault and the constants below are the tones the API
	// accepts; the prefer_ variants fall back to the default when the target
	// language does not support the tone.
	WritingToneDefault            WritingTone = "default"
	WritingToneEnthusiastic       WritingTone = "enthusiastic"
	WritingToneFriendly           WritingTone = "friendly"
	WritingToneConfident          WritingTone = "confident"
	WritingToneDiplomatic         WritingTone = "diplomatic"
	WritingTonePreferEnthusiastic WritingTone = "prefer_enthusiastic"
	WritingTonePreferFriendly     WritingTone = "prefer_friendly"
	WritingTonePreferConfident    WritingTone = "prefer_confident"
	WritingTonePreferDiplomatic   WritingTone = "prefer_diplomatic"
)

// WriteResult is a single improved text from POST /v2/write/rephrase or
// POST /v2/write/correct.
type WriteResult struct {
	// Text is the improved text.
	Text string `json:"text"`
	// DetectedSourceLang is the language DeepL detected in the input.
	DetectedSourceLang string `json:"detected_source_language"`
	// TargetLang is the language of the improved text.
	TargetLang string `json:"target_language"`
}

type writeResponse struct {
	Improvements []WriteResult `json:"improvements"`
}

// RephraseTextOptions are the optional parameters of [Client.RephraseText]
// and [Client.RephraseTexts]. Empty strings are unset and not sent.
type RephraseTextOptions struct {
	// TargetLang is the language of the improved text; "" keeps the language
	// of the input.
	TargetLang string
	// WritingStyle is the desired writing style of the improved text.
	WritingStyle WritingStyle
	// Tone is the desired tone of the improved text. Whether WritingStyle and
	// Tone can be combined is decided by the API.
	Tone WritingTone
}

// CorrectTextOptions are the optional parameters of [Client.CorrectText] and
// [Client.CorrectTexts]. Empty strings are unset and not sent.
type CorrectTextOptions struct {
	// TargetLang is the language of the corrected text; "" keeps the language
	// of the input.
	TargetLang string
}

// writeRequest is the wire body of POST /v2/write/rephrase and
// POST /v2/write/correct. Unset options are omitted.
type writeRequest struct {
	Text         []string     `json:"text"`
	TargetLang   string       `json:"target_lang,omitempty"`
	WritingStyle WritingStyle `json:"writing_style,omitempty"`
	Tone         WritingTone  `json:"tone,omitempty"`
}

// RephraseText improves text, optionally in a writing style or tone. See
// [RephraseTextOptions]; opts may be nil. It returns an [*ArgumentError]
// without sending a request for an empty text.
func (c *Client) RephraseText(ctx context.Context, text string, opts *RephraseTextOptions, reqOpts ...RequestOption) (WriteResult, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return WriteResult{}, err
	}
	results, err := c.rephrase(ctx, rc, []string{text}, opts)
	if err != nil {
		return WriteResult{}, err
	}
	return results[0], nil
}

// RephraseTexts improves texts and returns one result per text, in order. It
// works like [Client.RephraseText], and additionally returns an
// [*ArgumentError] for an empty list and an [*Error] if the response holds
// fewer or more results than texts.
func (c *Client) RephraseTexts(ctx context.Context, texts []string, opts *RephraseTextOptions, reqOpts ...RequestOption) ([]WriteResult, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return nil, err
	}
	return c.rephrase(ctx, rc, texts, opts)
}

func (c *Client) rephrase(ctx context.Context, rc *requestConfig, texts []string, opts *RephraseTextOptions) ([]WriteResult, error) {
	req := writeRequest{Text: texts}
	if opts != nil {
		req.TargetLang = opts.TargetLang
		req.WritingStyle = opts.WritingStyle
		req.Tone = opts.Tone
	}
	return c.write(ctx, rc, "/v2/write/rephrase", req)
}

// CorrectText fixes spelling and grammar in text without rewriting it for
// style or tone. See [CorrectTextOptions]; opts may be nil. It returns an
// [*ArgumentError] without sending a request for an empty text.
func (c *Client) CorrectText(ctx context.Context, text string, opts *CorrectTextOptions, reqOpts ...RequestOption) (WriteResult, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return WriteResult{}, err
	}
	results, err := c.correct(ctx, rc, []string{text}, opts)
	if err != nil {
		return WriteResult{}, err
	}
	return results[0], nil
}

// CorrectTexts corrects texts and returns one result per text, in order. It
// works like [Client.CorrectText], and additionally returns an
// [*ArgumentError] for an empty list and an [*Error] if the response holds
// fewer or more results than texts.
func (c *Client) CorrectTexts(ctx context.Context, texts []string, opts *CorrectTextOptions, reqOpts ...RequestOption) ([]WriteResult, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return nil, err
	}
	return c.correct(ctx, rc, texts, opts)
}

func (c *Client) correct(ctx context.Context, rc *requestConfig, texts []string, opts *CorrectTextOptions) ([]WriteResult, error) {
	req := writeRequest{Text: texts}
	if opts != nil {
		req.TargetLang = opts.TargetLang
	}
	return c.write(ctx, rc, "/v2/write/correct", req)
}

// write sends a rephrase or correct request. Both are retried on 429/5xx
// (they create nothing).
func (c *Client) write(ctx context.Context, rc *requestConfig, path string, req writeRequest) ([]WriteResult, error) {
	if len(req.Text) == 0 {
		return nil, newArgumentError("texts must not be empty")
	}
	for _, t := range req.Text {
		if t == "" {
			return nil, newArgumentError("text must not be empty")
		}
	}
	var resp writeResponse
	if err := c.sendJSON(ctx, rc, http.MethodPost, path, req, false, &resp); err != nil {
		return nil, err
	}
	if len(resp.Improvements) != len(req.Text) {
		return nil, &Error{Message: fmt.Sprintf("expected %d improvements in the response, received %d",
			len(req.Text), len(resp.Improvements))}
	}
	return resp.Improvements, nil
}
