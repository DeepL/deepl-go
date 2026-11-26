package deepl

import (
	"context"
	"net/url"
	"strings"
)

// GetSourceLanguages returns the languages the API can translate text from,
// from GET /v3/languages?resource=translate_text. Codes are upper case
// ("EN", "PT-BR"), like [TextResult.DetectedSourceLang]. SupportsFormality is
// nil on source languages.
func (c *Client) GetSourceLanguages(ctx context.Context) ([]Language, error) {
	langs, err := c.getLanguages(ctx, url.Values{"resource": {string(LanguageResourceNameTranslateText)}})
	if err != nil {
		return nil, err
	}
	out := []Language{}
	for _, l := range langs {
		if l.UsableAsSource {
			out = append(out, Language{Code: strings.ToUpper(l.Code), Name: l.Name})
		}
	}
	return out, nil
}

// GetTargetLanguages returns the languages the API can translate text into,
// from GET /v3/languages?resource=translate_text, with SupportsFormality set
// on each. Codes are upper case, as on [Client.GetSourceLanguages].
func (c *Client) GetTargetLanguages(ctx context.Context) ([]Language, error) {
	langs, err := c.getLanguages(ctx, url.Values{"resource": {string(LanguageResourceNameTranslateText)}})
	if err != nil {
		return nil, err
	}
	out := []Language{}
	for _, l := range langs {
		if l.UsableAsTarget {
			_, formality := l.Features["formality"]
			out = append(out, Language{Code: strings.ToUpper(l.Code), Name: l.Name, SupportsFormality: Ptr(formality)})
		}
	}
	return out, nil
}

// GetGlossaryLanguages returns the source/target language pairs usable in
// glossaries, from GET /v3/languages?resource=glossary: every language usable
// as a source paired with every other language usable as a target. Codes are
// kept as the API returns them (lower case, like glossary dictionaries).
func (c *Client) GetGlossaryLanguages(ctx context.Context) ([]GlossaryLanguagePair, error) {
	langs, err := c.getLanguages(ctx, url.Values{"resource": {string(LanguageResourceNameGlossary)}})
	if err != nil {
		return nil, err
	}
	out := []GlossaryLanguagePair{}
	for _, src := range langs {
		if !src.UsableAsSource {
			continue
		}
		for _, tgt := range langs {
			if tgt.UsableAsTarget && tgt.Code != src.Code {
				out = append(out, GlossaryLanguagePair{SourceLang: src.Code, TargetLang: tgt.Code})
			}
		}
	}
	return out, nil
}

// GetLanguageResources returns the API resources languages can be queried for
// (GET /v3/languages/resources), with their features and whether each feature
// needs support from the source and/or target language.
func (c *Client) GetLanguageResources(ctx context.Context) ([]LanguageResource, error) {
	var wire []struct {
		Name     LanguageResourceName `json:"name"`
		Features []ResourceFeature    `json:"features"`
	}
	if err := c.get(ctx, "/v3/languages/resources", nil, &wire); err != nil {
		return nil, err
	}
	out := make([]LanguageResource, len(wire))
	for i, r := range wire {
		features := make(map[string]ResourceFeature, len(r.Features))
		for _, f := range r.Features {
			features[f.Name] = f
		}
		out[i] = LanguageResource{Name: r.Name, Features: features}
	}
	return out, nil
}

// GetLanguagesForResourceOptions are the optional parameters of
// [Client.GetLanguagesForResource].
type GetLanguagesForResourceOptions struct {
	// Include adds beta languages and features, or ones relying on external
	// providers; each value is sent as its own `include` query parameter.
	Include []LanguageInclude
}

// GetLanguagesForResource returns the languages supported by resource
// (GET /v3/languages), with codes as the API returns them. An empty resource
// returns an [*ArgumentError] without sending a request.
func (c *Client) GetLanguagesForResource(ctx context.Context, resource LanguageResourceName, opts *GetLanguagesForResourceOptions) ([]LanguageSupport, error) {
	if resource == "" {
		return nil, newArgumentError("resource must not be empty")
	}
	q := url.Values{"resource": {string(resource)}}
	if opts != nil {
		for _, inc := range opts.Include {
			q.Add("include", string(inc))
		}
	}
	return c.getLanguages(ctx, q)
}

func (c *Client) getLanguages(ctx context.Context, q url.Values) ([]LanguageSupport, error) {
	var out []LanguageSupport
	if err := c.get(ctx, "/v3/languages", q, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetUsage returns account usage and limits for the current billing period.
func (c *Client) GetUsage(ctx context.Context) (Usage, error) {
	var u Usage
	if err := c.get(ctx, "/v2/usage", nil, &u); err != nil {
		return Usage{}, err
	}
	return u, nil
}
