package deepl

import (
	"context"
	"net/http"
	"net/url"
)

type createGlossaryRequest struct {
	Name         string               `json:"name"`
	Dictionaries []GlossaryDictionary `json:"dictionaries"`
}

type nameBody struct {
	Name string `json:"name"`
}

// CreateGlossary creates a multilingual (v3) glossary from one or more
// dictionaries. As a create, it is retried only on 429 and on failures before the
// request was sent, so a retry never duplicates the glossary.
func (c *Client) CreateGlossary(ctx context.Context, name string, dictionaries []GlossaryDictionary) (Glossary, error) {
	var g Glossary
	body := createGlossaryRequest{Name: name, Dictionaries: dictionaries}
	if err := c.sendJSON(ctx, http.MethodPost, "/v3/glossaries", body, nil, true, &g); err != nil {
		return Glossary{}, err
	}
	return g, nil
}

// ListGlossaries lists all glossaries and their metadata (without entries).
func (c *Client) ListGlossaries(ctx context.Context) ([]Glossary, error) {
	var w glossaryList
	if err := c.get(ctx, "/v3/glossaries", nil, &w); err != nil {
		return nil, err
	}
	return w.Glossaries, nil
}

// GetGlossary fetches a single glossary's metadata by ID.
func (c *Client) GetGlossary(ctx context.Context, glossaryID string) (Glossary, error) {
	var g Glossary
	if err := c.get(ctx, "/v3/glossaries/"+escapePath(glossaryID), nil, &g); err != nil {
		return Glossary{}, err
	}
	return g, nil
}

// RenameGlossary renames a glossary (a PATCH of just its name).
func (c *Client) RenameGlossary(ctx context.Context, glossaryID, name string) (Glossary, error) {
	var g Glossary
	if err := c.sendJSON(ctx, http.MethodPatch, "/v3/glossaries/"+escapePath(glossaryID), nameBody{Name: name}, nil, false, &g); err != nil {
		return Glossary{}, err
	}
	return g, nil
}

// DeleteGlossary deletes a glossary by ID.
func (c *Client) DeleteGlossary(ctx context.Context, glossaryID string) error {
	return c.del(ctx, "/v3/glossaries/"+escapePath(glossaryID), nil)
}

// GetGlossaryEntries fetches the entries of one glossary dictionary, identified
// by its language pair. The returned dictionary carries the entries as a string.
func (c *Client) GetGlossaryEntries(ctx context.Context, glossaryID, sourceLang, targetLang string) (GlossaryDictionary, error) {
	var w glossaryEntriesResponse
	q := url.Values{"source_lang": {sourceLang}, "target_lang": {targetLang}}
	if err := c.get(ctx, "/v3/glossaries/"+escapePath(glossaryID)+"/entries", q, &w); err != nil {
		return GlossaryDictionary{}, err
	}
	if len(w.Dictionaries) == 0 {
		return GlossaryDictionary{}, &Error{Message: "glossary entries response contained no dictionary", HTTPStatusCode: http.StatusOK}
	}
	return w.Dictionaries[0], nil
}

// ReplaceGlossaryDictionary creates or replaces the dictionary for one language
// pair in a glossary, returning its updated metadata.
func (c *Client) ReplaceGlossaryDictionary(ctx context.Context, glossaryID string, dictionary GlossaryDictionary) (GlossaryDictionaryInfo, error) {
	var info GlossaryDictionaryInfo
	if err := c.sendJSON(ctx, http.MethodPut, "/v3/glossaries/"+escapePath(glossaryID)+"/dictionaries", dictionary, nil, false, &info); err != nil {
		return GlossaryDictionaryInfo{}, err
	}
	return info, nil
}

// DeleteGlossaryDictionary deletes the dictionary for one language pair.
func (c *Client) DeleteGlossaryDictionary(ctx context.Context, glossaryID, sourceLang, targetLang string) error {
	q := url.Values{"source_lang": {sourceLang}, "target_lang": {targetLang}}
	return c.del(ctx, "/v3/glossaries/"+escapePath(glossaryID)+"/dictionaries", q)
}
