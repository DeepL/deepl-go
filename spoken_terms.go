package deepl

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SpokenTermsEntries are the terms of one language in a spoken terms
// collection: the input of [Client.CreateSpokenTerms],
// [Client.UpdateSpokenTerms] and [Client.ReplaceSpokenTermsList], and the
// result of [Client.GetSpokenTermsEntries]. Before any request is sent, every
// term is trimmed of surrounding white space and sent trimmed; a term that is
// then empty or contains a C0 or C1 control character, U+2028 or U+2029 is an
// [*ArgumentError].
type SpokenTermsEntries struct {
	// Lang is the language code of the terms, e.g. "en".
	Lang string `json:"lang"`
	// Entries are the terms, one per element.
	Entries []string `json:"entries"`
}

// SpokenTermsList describes one language's term list of a spoken terms
// collection, without its terms.
type SpokenTermsList struct {
	Lang       string `json:"lang"`
	EntryCount int    `json:"entry_count"`
}

// SpokenTerms is a spoken terms collection's metadata. Terms are fetched per
// language with [Client.GetSpokenTermsEntries].
type SpokenTerms struct {
	ID           SpokenTermsID     `json:"spoken_terms_id"`
	Name         string            `json:"name"`
	CreationTime time.Time         `json:"creation_time"`
	TermLists    []SpokenTermsList `json:"term_lists"`
}

// CreateSpokenTermsOptions are the optional parameters of
// [Client.CreateSpokenTerms].
type CreateSpokenTermsOptions struct{}

// UpdateSpokenTermsOptions are the changes of [Client.UpdateSpokenTerms]. Only
// the fields set are sent; with none set the body is {}.
type UpdateSpokenTermsOptions struct {
	// Name is the new name; "" leaves it unchanged.
	Name string
	// TermLists are merged into the collection: each list's terms are merged
	// into the list of the same language, which is created if missing. nil
	// leaves the term lists unchanged; an empty non-nil slice is sent as [].
	TermLists []SpokenTermsEntries
}

// ReplaceSpokenTermsListOptions are the optional parameters of
// [Client.ReplaceSpokenTermsList].
type ReplaceSpokenTermsListOptions struct{}

// spokenTermsListBody is one term list on the wire: terms joined by newlines.
type spokenTermsListBody struct {
	Lang    string `json:"lang"`
	Entries string `json:"entries"`
}

type spokenTermsCollection struct {
	SpokenTerms []SpokenTerms `json:"spoken_terms"`
}

// spokenTermsBody checks the language and every term and joins the trimmed
// terms with newlines.
func spokenTermsBody(e SpokenTermsEntries) (spokenTermsListBody, error) {
	if e.Lang == "" {
		return spokenTermsListBody{}, newArgumentError("lang must not be empty")
	}
	terms := make([]string, len(e.Entries))
	for i, term := range e.Entries {
		t, err := validTerm("spoken", term)
		if err != nil {
			return spokenTermsListBody{}, err
		}
		terms[i] = t
	}
	return spokenTermsListBody{Lang: e.Lang, Entries: strings.Join(terms, "\n")}, nil
}

func spokenTermsBodies(lists []SpokenTermsEntries) ([]spokenTermsListBody, error) {
	if lists == nil {
		return nil, nil
	}
	bodies := make([]spokenTermsListBody, len(lists))
	for i, l := range lists {
		b, err := spokenTermsBody(l)
		if err != nil {
			return nil, err
		}
		bodies[i] = b
	}
	return bodies, nil
}

// spokenTermsPath returns the collection's URL path, or an [*ArgumentError]
// for an empty id.
func spokenTermsPath(id SpokenTermsID) (string, error) {
	if id == "" {
		return "", newArgumentError("spoken terms id must not be empty")
	}
	return "/v3/spoken-terms/" + escapePath(string(id)), nil
}

// spokenTermsPathAndLang checks the collection and the language.
func spokenTermsPathAndLang(id SpokenTermsID, lang string) (string, url.Values, error) {
	path, err := spokenTermsPath(id)
	if err != nil {
		return "", nil, err
	}
	if lang == "" {
		return "", nil, newArgumentError("lang must not be empty")
	}
	return path, url.Values{"lang": {lang}}, nil
}

// CreateSpokenTerms creates a spoken terms collection with one term list per
// language. Spoken terms improve how the given terms are recognized in speech.
// As a create, it is retried only on 429 and on failures before the request was
// sent, so a retry never duplicates the collection.
//
// It returns an [*ArgumentError] without sending a request for an empty name, a
// term list with an empty language or an invalid term (see
// [SpokenTermsEntries]). An empty list of term lists is sent as is: the API
// schema requires the field but no entry.
func (c *Client) CreateSpokenTerms(ctx context.Context, name string, termLists []SpokenTermsEntries, opts *CreateSpokenTermsOptions, reqOpts ...RequestOption) (SpokenTerms, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return SpokenTerms{}, err
	}
	if name == "" {
		return SpokenTerms{}, newArgumentError("name must not be empty")
	}
	bodies, err := spokenTermsBodies(termLists)
	if err != nil {
		return SpokenTerms{}, err
	}
	if bodies == nil {
		bodies = []spokenTermsListBody{}
	}
	body := struct {
		Name      string                `json:"name"`
		TermLists []spokenTermsListBody `json:"term_lists"`
	}{name, bodies}
	var st SpokenTerms
	if err := c.sendJSON(ctx, rc, http.MethodPost, "/v3/spoken-terms", body, true, &st); err != nil {
		return SpokenTerms{}, err
	}
	return st, nil
}

// ListSpokenTermsOptions are the optional parameters of
// [Client.ListSpokenTerms].
type ListSpokenTermsOptions struct{}

// ListSpokenTerms returns every spoken terms collection of the account, without
// the terms.
func (c *Client) ListSpokenTerms(ctx context.Context, opts *ListSpokenTermsOptions, reqOpts ...RequestOption) ([]SpokenTerms, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return nil, err
	}
	var w spokenTermsCollection
	if err := c.get(ctx, rc, "/v3/spoken-terms", nil, &w); err != nil {
		return nil, err
	}
	return w.SpokenTerms, nil
}

// GetSpokenTerms fetches a spoken terms collection's metadata, without the
// terms. It returns an [*ArgumentError] without sending a request for an
// empty id.
func (c *Client) GetSpokenTerms(ctx context.Context, id SpokenTermsID, reqOpts ...RequestOption) (SpokenTerms, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return SpokenTerms{}, err
	}
	path, err := spokenTermsPath(id)
	if err != nil {
		return SpokenTerms{}, err
	}
	var st SpokenTerms
	if err := c.get(ctx, rc, path, nil, &st); err != nil {
		return SpokenTerms{}, err
	}
	return st, nil
}

// UpdateSpokenTerms changes the name and merges term lists (see
// [UpdateSpokenTermsOptions]); with nil options the body is {} and nothing
// changes. It returns an [*ArgumentError] without sending a request for an
// empty id, or a term list with an empty language or an
// invalid term.
func (c *Client) UpdateSpokenTerms(ctx context.Context, id SpokenTermsID, opts *UpdateSpokenTermsOptions, reqOpts ...RequestOption) (SpokenTerms, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return SpokenTerms{}, err
	}
	path, err := spokenTermsPath(id)
	if err != nil {
		return SpokenTerms{}, err
	}
	var o UpdateSpokenTermsOptions
	if opts != nil {
		o = *opts
	}
	bodies, err := spokenTermsBodies(o.TermLists)
	if err != nil {
		return SpokenTerms{}, err
	}
	body := struct {
		Name      string                 `json:"name,omitempty"`
		TermLists *[]spokenTermsListBody `json:"term_lists,omitempty"`
	}{Name: o.Name}
	if bodies != nil {
		body.TermLists = &bodies
	}
	var st SpokenTerms
	if err := c.sendJSON(ctx, rc, http.MethodPatch, path, body, false, &st); err != nil {
		return SpokenTerms{}, err
	}
	return st, nil
}

// DeleteSpokenTerms deletes a spoken terms collection. It returns an
// [*ArgumentError] without sending a request for an empty id.
func (c *Client) DeleteSpokenTerms(ctx context.Context, id SpokenTermsID, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	path, err := spokenTermsPath(id)
	if err != nil {
		return err
	}
	return c.del(ctx, rc, path, nil)
}

// GetSpokenTermsEntries fetches the terms of one language of a spoken terms
// collection; empty lines in the response are dropped. It returns an
// [*ArgumentError] without sending a request for an empty id, or an empty language.
func (c *Client) GetSpokenTermsEntries(ctx context.Context, id SpokenTermsID, lang string, reqOpts ...RequestOption) (SpokenTermsEntries, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return SpokenTermsEntries{}, err
	}
	path, q, err := spokenTermsPathAndLang(id, lang)
	if err != nil {
		return SpokenTermsEntries{}, err
	}
	var w spokenTermsListBody
	if err := c.get(ctx, rc, path+"/entries", q, &w); err != nil {
		return SpokenTermsEntries{}, err
	}
	terms := []string{}
	for _, t := range strings.Split(w.Entries, "\n") {
		if t != "" {
			terms = append(terms, t)
		}
	}
	return SpokenTermsEntries{Lang: w.Lang, Entries: terms}, nil
}

// ReplaceSpokenTermsList replaces the term list of entries.Lang in a spoken
// terms collection, or adds it if the collection has none for that language.
// It returns an [*ArgumentError] without sending a request for an empty id, an empty language or an invalid term.
func (c *Client) ReplaceSpokenTermsList(ctx context.Context, id SpokenTermsID, entries SpokenTermsEntries, opts *ReplaceSpokenTermsListOptions, reqOpts ...RequestOption) (SpokenTermsList, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return SpokenTermsList{}, err
	}
	path, err := spokenTermsPath(id)
	if err != nil {
		return SpokenTermsList{}, err
	}
	body, err := spokenTermsBody(entries)
	if err != nil {
		return SpokenTermsList{}, err
	}
	var l SpokenTermsList
	if err := c.sendJSON(ctx, rc, http.MethodPut, path+"/term-lists", body, false, &l); err != nil {
		return SpokenTermsList{}, err
	}
	return l, nil
}

// DeleteSpokenTermsList deletes the term list of one language from a spoken
// terms collection. It returns an [*ArgumentError] without sending a request
// for an empty id, or an empty language.
func (c *Client) DeleteSpokenTermsList(ctx context.Context, id SpokenTermsID, lang string, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	path, q, err := spokenTermsPathAndLang(id, lang)
	if err != nil {
		return err
	}
	return c.del(ctx, rc, path+"/term-lists", q)
}
