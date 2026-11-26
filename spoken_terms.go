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
	Lang string
	// Entries are the terms, one per element.
	Entries []string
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
	SpokenTermsID string            `json:"spoken_terms_id"`
	Name          string            `json:"name"`
	CreationTime  time.Time         `json:"creation_time"`
	TermLists     []SpokenTermsList `json:"term_lists"`
}

// CreateSpokenTermsOptions are the optional parameters of
// [Client.CreateSpokenTerms].
type CreateSpokenTermsOptions struct {
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

// UpdateSpokenTermsOptions are the changes of [Client.UpdateSpokenTerms]. Only
// the fields set are sent; with none set the body is {}.
type UpdateSpokenTermsOptions struct {
	// Name is the new name; "" leaves it unchanged.
	Name string
	// TermLists are merged into the collection: each list's terms are merged
	// into the list of the same language, which is created if missing. nil
	// leaves the term lists unchanged; an empty non-nil slice is sent as [].
	TermLists []SpokenTermsEntries
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

// ReplaceSpokenTermsListOptions are the optional parameters of
// [Client.ReplaceSpokenTermsList].
type ReplaceSpokenTermsListOptions struct {
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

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
// for a nil collection (also a nil *SpokenTerms) or one without an id.
func spokenTermsPath(spokenTerms SpokenTermsRef) (string, error) {
	if p, isPtr := spokenTerms.(*SpokenTerms); isPtr && p == nil {
		spokenTerms = nil
	}
	if spokenTerms == nil || spokenTerms.spokenTermsID() == "" {
		return "", newArgumentError("spokenTerms must not be empty")
	}
	return "/v3/spoken-terms/" + escapePath(spokenTerms.spokenTermsID()), nil
}

// spokenTermsPathAndLang checks the collection and the language.
func spokenTermsPathAndLang(spokenTerms SpokenTermsRef, lang string) (string, url.Values, error) {
	path, err := spokenTermsPath(spokenTerms)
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
// It returns an [*ArgumentError] without sending a request for a term list with
// an empty language or an invalid term (see [SpokenTermsEntries]).
func (c *Client) CreateSpokenTerms(ctx context.Context, name string, termLists []SpokenTermsEntries, opts *CreateSpokenTermsOptions) (SpokenTerms, error) {
	bodies, err := spokenTermsBodies(termLists)
	if err != nil {
		return SpokenTerms{}, err
	}
	if bodies == nil {
		bodies = []spokenTermsListBody{}
	}
	var extra map[string]any
	if opts != nil {
		extra = opts.ExtraBodyParameters
	}
	body := struct {
		Name      string                `json:"name"`
		TermLists []spokenTermsListBody `json:"term_lists"`
	}{name, bodies}
	var st SpokenTerms
	if err := c.sendJSON(ctx, http.MethodPost, "/v3/spoken-terms", body, extra, true, &st); err != nil {
		return SpokenTerms{}, err
	}
	return st, nil
}

// ListSpokenTerms returns every spoken terms collection of the account, without
// the terms.
func (c *Client) ListSpokenTerms(ctx context.Context) ([]SpokenTerms, error) {
	var w spokenTermsCollection
	if err := c.get(ctx, "/v3/spoken-terms", nil, &w); err != nil {
		return nil, err
	}
	return w.SpokenTerms, nil
}

// GetSpokenTerms fetches a spoken terms collection's metadata, without the
// terms. It returns an [*ArgumentError] without sending a request for a nil
// collection or one without an id.
func (c *Client) GetSpokenTerms(ctx context.Context, spokenTerms SpokenTermsRef) (SpokenTerms, error) {
	path, err := spokenTermsPath(spokenTerms)
	if err != nil {
		return SpokenTerms{}, err
	}
	var st SpokenTerms
	if err := c.get(ctx, path, nil, &st); err != nil {
		return SpokenTerms{}, err
	}
	return st, nil
}

// UpdateSpokenTerms changes the name and merges term lists (see
// [UpdateSpokenTermsOptions]); with nil options the body is {} and nothing
// changes. It returns an [*ArgumentError] without sending a request for a nil
// collection or one without an id, or a term list with an empty language or an
// invalid term.
func (c *Client) UpdateSpokenTerms(ctx context.Context, spokenTerms SpokenTermsRef, opts *UpdateSpokenTermsOptions) (SpokenTerms, error) {
	path, err := spokenTermsPath(spokenTerms)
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
	if err := c.sendJSON(ctx, http.MethodPatch, path, body, o.ExtraBodyParameters, false, &st); err != nil {
		return SpokenTerms{}, err
	}
	return st, nil
}

// DeleteSpokenTerms deletes a spoken terms collection. It returns an
// [*ArgumentError] without sending a request for a nil collection or one
// without an id.
func (c *Client) DeleteSpokenTerms(ctx context.Context, spokenTerms SpokenTermsRef) error {
	path, err := spokenTermsPath(spokenTerms)
	if err != nil {
		return err
	}
	return c.del(ctx, path, nil)
}

// GetSpokenTermsEntries fetches the terms of one language of a spoken terms
// collection; empty lines in the response are dropped. It returns an
// [*ArgumentError] without sending a request for a nil collection or one
// without an id, or an empty language.
func (c *Client) GetSpokenTermsEntries(ctx context.Context, spokenTerms SpokenTermsRef, lang string) (SpokenTermsEntries, error) {
	path, q, err := spokenTermsPathAndLang(spokenTerms, lang)
	if err != nil {
		return SpokenTermsEntries{}, err
	}
	var w spokenTermsListBody
	if err := c.get(ctx, path+"/entries", q, &w); err != nil {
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
// It returns an [*ArgumentError] without sending a request for a nil collection
// or one without an id, an empty language or an invalid term.
func (c *Client) ReplaceSpokenTermsList(ctx context.Context, spokenTerms SpokenTermsRef, entries SpokenTermsEntries, opts *ReplaceSpokenTermsListOptions) (SpokenTermsList, error) {
	path, err := spokenTermsPath(spokenTerms)
	if err != nil {
		return SpokenTermsList{}, err
	}
	body, err := spokenTermsBody(entries)
	if err != nil {
		return SpokenTermsList{}, err
	}
	var extra map[string]any
	if opts != nil {
		extra = opts.ExtraBodyParameters
	}
	var l SpokenTermsList
	if err := c.sendJSON(ctx, http.MethodPut, path+"/term-lists", body, extra, false, &l); err != nil {
		return SpokenTermsList{}, err
	}
	return l, nil
}

// DeleteSpokenTermsList deletes the term list of one language from a spoken
// terms collection. It returns an [*ArgumentError] without sending a request
// for a nil collection or one without an id, or an empty language.
func (c *Client) DeleteSpokenTermsList(ctx context.Context, spokenTerms SpokenTermsRef, lang string) error {
	path, q, err := spokenTermsPathAndLang(spokenTerms, lang)
	if err != nil {
		return err
	}
	return c.del(ctx, path+"/term-lists", q)
}
