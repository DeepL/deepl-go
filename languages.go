package deepl

import (
	"context"
	"net/url"
)

// GetSourceLanguages returns the source languages the API can translate from.
// SupportsFormality is always false on source languages.
func (c *Client) GetSourceLanguages(ctx context.Context) ([]Language, error) {
	var out []Language
	if err := c.getJSON(ctx, "/v2/languages", url.Values{"type": {"source"}}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetTargetLanguages returns the target languages the API can translate into,
// including which support the formality option.
func (c *Client) GetTargetLanguages(ctx context.Context) ([]Language, error) {
	var out []Language
	if err := c.getJSON(ctx, "/v2/languages", url.Values{"type": {"target"}}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetUsage returns account usage and limits for the current billing period.
func (c *Client) GetUsage(ctx context.Context) (Usage, error) {
	var u Usage
	if err := c.getJSON(ctx, "/v2/usage", nil, &u); err != nil {
		return Usage{}, err
	}
	return u, nil
}

// GetGlossaryLanguagePairs returns the source/target language pairs supported
// for glossaries.
func (c *Client) GetGlossaryLanguagePairs(ctx context.Context) ([]GlossaryLanguagePair, error) {
	var w glossaryLanguagePairs
	if err := c.getJSON(ctx, "/v2/glossary-language-pairs", nil, &w); err != nil {
		return nil, err
	}
	return w.SupportedLanguages, nil
}
