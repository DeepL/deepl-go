package deepl

import (
	"context"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// GlossaryEntries are the source/target term pairs of a glossary dictionary,
// keyed by source term. They go on the wire as TSV ([GlossaryEntries.ToTSV]);
// every term is trimmed and validated before any request is sent.
type GlossaryEntries map[string]string

// GlossaryEntriesFromTSV parses tab-separated entries: one "source<TAB>target"
// pair per line (LF, CRLF or CR), empty lines skipped. It returns an
// [*ArgumentError] for a line without exactly one tab or a repeated source term.
// Terms are validated when sent, not here.
func GlossaryEntriesFromTSV(tsv string) (GlossaryEntries, error) {
	entries := GlossaryEntries{}
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(tsv, "\r\n", "\n"), "\r", "\n"), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		switch {
		case len(parts) < 2:
			return nil, newArgumentError("missing tab character in glossary entry " + strconv.Quote(line))
		case len(parts) > 2:
			return nil, newArgumentError("duplicate tab character in glossary entry " + strconv.Quote(line))
		}
		if _, dup := entries[parts[0]]; dup {
			return nil, newArgumentError("duplicate source term " + strconv.Quote(parts[0]))
		}
		entries[parts[0]] = parts[1]
	}
	return entries, nil
}

// ToTSV returns the entries as TSV, one "source<TAB>target" line per entry,
// sorted by source term. Each term is trimmed of surrounding white space and
// written trimmed. It returns an [*ArgumentError] for a term that is empty
// after trimming or contains a C0 or C1 control character, U+2028 or U+2029.
func (e GlossaryEntries) ToTSV() (string, error) {
	sources := make([]string, 0, len(e))
	for s := range e {
		sources = append(sources, s)
	}
	sort.Strings(sources)
	var b strings.Builder
	for i, s := range sources {
		src, err := validTerm("glossary", s)
		if err != nil {
			return "", err
		}
		tgt, err := validTerm("glossary", e[s])
		if err != nil {
			return "", err
		}
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(src)
		b.WriteByte('\t')
		b.WriteString(tgt)
	}
	return b.String(), nil
}

// validTerm returns the trimmed glossary or spoken term, or an [*ArgumentError]
// if it is empty or contains a control character; kind names it in the message.
func validTerm(kind, term string) (string, error) {
	t := strings.TrimSpace(term)
	if t == "" {
		return "", newArgumentError(strconv.Quote(term) + " is not a valid " + kind + " term: empty after trimming")
	}
	for _, r := range t {
		if r <= 0x1f || (r >= 0x80 && r <= 0x9f) || r == 0x2028 || r == 0x2029 {
			return "", newArgumentError(kind + " term " + strconv.Quote(t) + " contains an invalid character " + strconv.QuoteRune(r))
		}
	}
	return t, nil
}

// GlossaryDictionary describes one dictionary (language pair) of
// a glossary, without its entries.
type GlossaryDictionary struct {
	SourceLang string `json:"source_lang"`
	TargetLang string `json:"target_lang"`
	EntryCount int    `json:"entry_count"`
}

// Glossary is a multilingual glossary's metadata. Entries are
// fetched per dictionary with [Client.GetMultilingualGlossaryDictionaryEntries].
type Glossary struct {
	ID           GlossaryID           `json:"glossary_id"`
	Name         string               `json:"name"`
	Dictionaries []GlossaryDictionary `json:"dictionaries"`
	CreationTime time.Time            `json:"creation_time"`
}

// GlossaryDictionaryEntries is one dictionary of a glossary with its
// entries.
type GlossaryDictionaryEntries struct {
	SourceLang string
	TargetLang string
	Entries    GlossaryEntries
}

// CreateMultilingualGlossaryOptions are the optional parameters of
// [Client.CreateMultilingualGlossary] and
// [Client.CreateMultilingualGlossaryFromCSV].
type CreateMultilingualGlossaryOptions struct{}

// ReplaceMultilingualGlossaryDictionaryOptions are the optional parameters of
// [Client.ReplaceMultilingualGlossaryDictionary] and
// [Client.ReplaceMultilingualGlossaryDictionaryFromCSV].
type ReplaceMultilingualGlossaryDictionaryOptions struct{}

// UpdateMultilingualGlossaryOptions are the changes of
// [Client.UpdateMultilingualGlossary]. Only the fields set are sent.
type UpdateMultilingualGlossaryOptions struct {
	// Name is the new name; "" leaves it unchanged.
	Name string
	// Dictionaries are merged into the glossary: each dictionary's entries are
	// merged into the dictionary of the same language pair, which is created if
	// missing. nil leaves the dictionaries unchanged.
	Dictionaries []GlossaryDictionaryEntries
}

// dictionaryBody is one element of a request's `dictionaries` list, and the
// body of a dictionary replace.
type dictionaryBody struct {
	SourceLang    string `json:"source_lang"`
	TargetLang    string `json:"target_lang"`
	Entries       string `json:"entries"`
	EntriesFormat string `json:"entries_format"`
}

type createGlossaryRequest struct {
	Name         string           `json:"name"`
	Dictionaries []dictionaryBody `json:"dictionaries"`
}

type updateGlossaryRequest struct {
	Name         string           `json:"name,omitempty"`
	Dictionaries []dictionaryBody `json:"dictionaries,omitempty"`
}

type glossaryList struct {
	Glossaries []Glossary `json:"glossaries"`
}

type glossaryEntriesResponse struct {
	Dictionaries []dictionaryBody `json:"dictionaries"`
}

// glossaryPath returns the glossary's URL path, or an [*ArgumentError] for an
// empty id.
func glossaryPath(id GlossaryID) (string, error) {
	if id == "" {
		return "", newArgumentError("glossary id must not be empty")
	}
	return "/v3/glossaries/" + escapePath(string(id)), nil
}

func checkLanguagePair(sourceLang, targetLang string) error {
	if sourceLang == "" {
		return newArgumentError("sourceLang must not be empty")
	}
	if targetLang == "" {
		return newArgumentError("targetLang must not be empty")
	}
	return nil
}

// tsvDictionary checks a dictionary and encodes its entries as TSV. An empty
// dictionary is an error only if requireEntries is set.
func tsvDictionary(d GlossaryDictionaryEntries, requireEntries bool) (dictionaryBody, error) {
	if err := checkLanguagePair(d.SourceLang, d.TargetLang); err != nil {
		return dictionaryBody{}, err
	}
	if requireEntries && len(d.Entries) == 0 {
		return dictionaryBody{}, newArgumentError("glossary dictionary entries must not be empty")
	}
	tsv, err := d.Entries.ToTSV()
	if err != nil {
		return dictionaryBody{}, err
	}
	return dictionaryBody{SourceLang: d.SourceLang, TargetLang: d.TargetLang, Entries: tsv, EntriesFormat: "tsv"}, nil
}

func csvDictionary(sourceLang, targetLang, csv string) (dictionaryBody, error) {
	if err := checkLanguagePair(sourceLang, targetLang); err != nil {
		return dictionaryBody{}, err
	}
	return dictionaryBody{SourceLang: sourceLang, TargetLang: targetLang, Entries: csv, EntriesFormat: "csv"}, nil
}

// CreateMultilingualGlossary creates a glossary with one dictionary per
// language pair. As a create, it is retried only on 429 and on failures before
// the request was sent, so a retry never duplicates the glossary.
//
// It returns an [*ArgumentError] without sending a request for an empty name,
// no dictionaries, a dictionary without entries or with an empty language, or
// an invalid term (see [GlossaryEntries.ToTSV]).
func (c *Client) CreateMultilingualGlossary(ctx context.Context, name string, dictionaries []GlossaryDictionaryEntries, opts *CreateMultilingualGlossaryOptions, reqOpts ...RequestOption) (Glossary, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return Glossary{}, err
	}
	if name == "" {
		return Glossary{}, newArgumentError("name must not be empty")
	}
	if len(dictionaries) == 0 {
		return Glossary{}, newArgumentError("dictionaries must not be empty")
	}
	body := createGlossaryRequest{Name: name}
	for _, d := range dictionaries {
		db, err := tsvDictionary(d, true)
		if err != nil {
			return Glossary{}, err
		}
		body.Dictionaries = append(body.Dictionaries, db)
	}
	return c.createGlossary(ctx, rc, body)
}

// CreateMultilingualGlossaryFromCSV creates a glossary with one dictionary whose
// entries are given as CSV (source term, target term per row). Retried like
// [Client.CreateMultilingualGlossary].
//
// It returns an [*ArgumentError] without sending a request for an empty name or
// language.
func (c *Client) CreateMultilingualGlossaryFromCSV(ctx context.Context, name, sourceLang, targetLang, csv string, opts *CreateMultilingualGlossaryOptions, reqOpts ...RequestOption) (Glossary, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return Glossary{}, err
	}
	if name == "" {
		return Glossary{}, newArgumentError("name must not be empty")
	}
	db, err := csvDictionary(sourceLang, targetLang, csv)
	if err != nil {
		return Glossary{}, err
	}
	return c.createGlossary(ctx, rc, createGlossaryRequest{Name: name, Dictionaries: []dictionaryBody{db}})
}

func (c *Client) createGlossary(ctx context.Context, rc *requestConfig, body createGlossaryRequest) (Glossary, error) {
	var g Glossary
	if err := c.sendJSON(ctx, rc, http.MethodPost, "/v3/glossaries", body, true, &g); err != nil {
		return Glossary{}, err
	}
	return g, nil
}

// ListMultilingualGlossaries lists all glossaries and their metadata (without
// entries).
func (c *Client) ListMultilingualGlossaries(ctx context.Context, reqOpts ...RequestOption) ([]Glossary, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return nil, err
	}
	var w glossaryList
	if err := c.get(ctx, rc, "/v3/glossaries", nil, &w); err != nil {
		return nil, err
	}
	return w.Glossaries, nil
}

// GetMultilingualGlossary fetches a glossary's metadata. It returns an
// [*ArgumentError] for an empty id.
func (c *Client) GetMultilingualGlossary(ctx context.Context, id GlossaryID, reqOpts ...RequestOption) (Glossary, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return Glossary{}, err
	}
	path, err := glossaryPath(id)
	if err != nil {
		return Glossary{}, err
	}
	var g Glossary
	if err := c.get(ctx, rc, path, nil, &g); err != nil {
		return Glossary{}, err
	}
	return g, nil
}

// UpdateMultilingualGlossary changes a glossary's name and merges entries into
// its dictionaries (see [UpdateMultilingualGlossaryOptions]). Only the fields
// set are sent; with nil options the body is {}.
//
// It returns an [*ArgumentError] without sending a request for an empty id, a
// dictionary with an empty language, or an invalid term.
func (c *Client) UpdateMultilingualGlossary(ctx context.Context, id GlossaryID, opts *UpdateMultilingualGlossaryOptions, reqOpts ...RequestOption) (Glossary, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return Glossary{}, err
	}
	var o UpdateMultilingualGlossaryOptions
	if opts != nil {
		o = *opts
	}
	body := updateGlossaryRequest{Name: o.Name}
	for _, d := range o.Dictionaries {
		db, err := tsvDictionary(d, false)
		if err != nil {
			return Glossary{}, err
		}
		body.Dictionaries = append(body.Dictionaries, db)
	}
	return c.patchGlossary(ctx, rc, id, body)
}

// UpdateMultilingualGlossaryName renames a glossary. It returns an
// [*ArgumentError] without sending a request for an empty id or name.
func (c *Client) UpdateMultilingualGlossaryName(ctx context.Context, id GlossaryID, name string, reqOpts ...RequestOption) (Glossary, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return Glossary{}, err
	}
	if name == "" {
		return Glossary{}, newArgumentError("name must not be empty")
	}
	return c.patchGlossary(ctx, rc, id, updateGlossaryRequest{Name: name})
}

// UpdateMultilingualGlossaryDictionary merges the dictionary's entries into the
// glossary's dictionary of the same language pair, creating it if missing.
//
// It returns an [*ArgumentError] without sending a request for an empty id, a
// dictionary without entries or with an empty language, or an invalid term.
func (c *Client) UpdateMultilingualGlossaryDictionary(ctx context.Context, id GlossaryID, dictionary GlossaryDictionaryEntries, reqOpts ...RequestOption) (Glossary, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return Glossary{}, err
	}
	db, err := tsvDictionary(dictionary, true)
	if err != nil {
		return Glossary{}, err
	}
	return c.patchGlossary(ctx, rc, id, updateGlossaryRequest{Dictionaries: []dictionaryBody{db}})
}

// UpdateMultilingualGlossaryDictionaryFromCSV merges CSV entries into the
// glossary's dictionary for the language pair, creating it if missing.
//
// It returns an [*ArgumentError] without sending a request for an empty id,
// empty CSV content, or an empty language.
func (c *Client) UpdateMultilingualGlossaryDictionaryFromCSV(ctx context.Context, id GlossaryID, sourceLang, targetLang, csv string, reqOpts ...RequestOption) (Glossary, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return Glossary{}, err
	}
	db, err := csvDictionaryNonEmpty(sourceLang, targetLang, csv)
	if err != nil {
		return Glossary{}, err
	}
	return c.patchGlossary(ctx, rc, id, updateGlossaryRequest{Dictionaries: []dictionaryBody{db}})
}

func (c *Client) patchGlossary(ctx context.Context, rc *requestConfig, id GlossaryID, body updateGlossaryRequest) (Glossary, error) {
	path, err := glossaryPath(id)
	if err != nil {
		return Glossary{}, err
	}
	var g Glossary
	if err := c.sendJSON(ctx, rc, http.MethodPatch, path, body, false, &g); err != nil {
		return Glossary{}, err
	}
	return g, nil
}

// ReplaceMultilingualGlossaryDictionary replaces the entries of the glossary's
// dictionary for the language pair, creating it if missing.
//
// It returns an [*ArgumentError] without sending a request for an empty id, a
// dictionary without entries or with an empty language, or an invalid term.
func (c *Client) ReplaceMultilingualGlossaryDictionary(ctx context.Context, id GlossaryID, dictionary GlossaryDictionaryEntries, opts *ReplaceMultilingualGlossaryDictionaryOptions, reqOpts ...RequestOption) (GlossaryDictionary, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return GlossaryDictionary{}, err
	}
	db, err := tsvDictionary(dictionary, true)
	if err != nil {
		return GlossaryDictionary{}, err
	}
	return c.putDictionary(ctx, rc, id, db)
}

// ReplaceMultilingualGlossaryDictionaryFromCSV replaces the entries of the
// glossary's dictionary for the language pair with CSV entries, creating it if
// missing.
//
// It returns an [*ArgumentError] without sending a request for an empty id,
// empty CSV content, or an empty language.
func (c *Client) ReplaceMultilingualGlossaryDictionaryFromCSV(ctx context.Context, id GlossaryID, sourceLang, targetLang, csv string, opts *ReplaceMultilingualGlossaryDictionaryOptions, reqOpts ...RequestOption) (GlossaryDictionary, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return GlossaryDictionary{}, err
	}
	db, err := csvDictionaryNonEmpty(sourceLang, targetLang, csv)
	if err != nil {
		return GlossaryDictionary{}, err
	}
	return c.putDictionary(ctx, rc, id, db)
}

func (c *Client) putDictionary(ctx context.Context, rc *requestConfig, id GlossaryID, db dictionaryBody) (GlossaryDictionary, error) {
	path, err := glossaryPath(id)
	if err != nil {
		return GlossaryDictionary{}, err
	}
	var info GlossaryDictionary
	if err := c.sendJSON(ctx, rc, http.MethodPut, path+"/dictionaries", db, false, &info); err != nil {
		return GlossaryDictionary{}, err
	}
	return info, nil
}

func csvDictionaryNonEmpty(sourceLang, targetLang, csv string) (dictionaryBody, error) {
	if csv == "" {
		return dictionaryBody{}, newArgumentError("CSV content must not be empty")
	}
	return csvDictionary(sourceLang, targetLang, csv)
}

// GetMultilingualGlossaryDictionaryEntries fetches the entries of the glossary's
// dictionary for the language pair. It returns an [*Error] matching
// [ErrNotFound] when the response holds no dictionary, and an [*ArgumentError]
// without sending a request for an empty id or language.
func (c *Client) GetMultilingualGlossaryDictionaryEntries(ctx context.Context, id GlossaryID, sourceLang, targetLang string, reqOpts ...RequestOption) (GlossaryDictionaryEntries, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return GlossaryDictionaryEntries{}, err
	}
	path, err := glossaryPath(id)
	if err != nil {
		return GlossaryDictionaryEntries{}, err
	}
	if err := checkLanguagePair(sourceLang, targetLang); err != nil {
		return GlossaryDictionaryEntries{}, err
	}
	var w glossaryEntriesResponse
	q := url.Values{"source_lang": {sourceLang}, "target_lang": {targetLang}}
	if err := c.get(ctx, rc, path+"/entries", q, &w); err != nil {
		return GlossaryDictionaryEntries{}, err
	}
	if len(w.Dictionaries) == 0 {
		return GlossaryDictionaryEntries{}, &Error{
			Message: "glossary dictionary not found", kind: ErrNotFound,
		}
	}
	d := w.Dictionaries[0]
	entries, err := GlossaryEntriesFromTSV(d.Entries)
	if err != nil {
		return GlossaryDictionaryEntries{}, decodeError(http.StatusOK, err.Error())
	}
	return GlossaryDictionaryEntries{SourceLang: d.SourceLang, TargetLang: d.TargetLang, Entries: entries}, nil
}

// DeleteMultilingualGlossaryDictionary deletes the glossary's dictionary for
// the language pair. It returns an [*ArgumentError] without sending a request
// for an empty id or language.
func (c *Client) DeleteMultilingualGlossaryDictionary(ctx context.Context, id GlossaryID, sourceLang, targetLang string, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	path, err := glossaryPath(id)
	if err != nil {
		return err
	}
	if err := checkLanguagePair(sourceLang, targetLang); err != nil {
		return err
	}
	q := url.Values{"source_lang": {sourceLang}, "target_lang": {targetLang}}
	return c.del(ctx, rc, path+"/dictionaries", q)
}

// DeleteMultilingualGlossary deletes a glossary. It returns an [*ArgumentError]
// without sending a request for an empty id.
func (c *Client) DeleteMultilingualGlossary(ctx context.Context, id GlossaryID, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	path, err := glossaryPath(id)
	if err != nil {
		return err
	}
	return c.del(ctx, rc, path, nil)
}
