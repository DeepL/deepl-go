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

// MultilingualGlossaryDictionaryInfo describes one dictionary (language pair) of
// a glossary, without its entries.
type MultilingualGlossaryDictionaryInfo struct {
	SourceLang string `json:"source_lang"`
	TargetLang string `json:"target_lang"`
	EntryCount int    `json:"entry_count"`
}

// MultilingualGlossaryInfo is a multilingual glossary's metadata. Entries are
// fetched per dictionary with [Client.GetMultilingualGlossaryDictionaryEntries].
type MultilingualGlossaryInfo struct {
	GlossaryID   string                               `json:"glossary_id"`
	Name         string                               `json:"name"`
	Dictionaries []MultilingualGlossaryDictionaryInfo `json:"dictionaries"`
	CreationTime time.Time                            `json:"creation_time"`
}

// MultilingualGlossaryDictionaryEntries is one dictionary of a glossary with its
// entries.
type MultilingualGlossaryDictionaryEntries struct {
	SourceLang string
	TargetLang string
	Entries    GlossaryEntries
}

// BaseRequestOptions carry only extra body parameters, for methods without
// options of their own.
type BaseRequestOptions struct {
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

// CreateMultilingualGlossaryOptions are the optional parameters of
// [Client.CreateMultilingualGlossary] and
// [Client.CreateMultilingualGlossaryFromCSV].
type CreateMultilingualGlossaryOptions struct {
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

// ReplaceMultilingualGlossaryDictionaryOptions are the optional parameters of
// [Client.ReplaceMultilingualGlossaryDictionary] and
// [Client.ReplaceMultilingualGlossaryDictionaryFromCSV].
type ReplaceMultilingualGlossaryDictionaryOptions struct {
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

// UpdateMultilingualGlossaryOptions are the changes of
// [Client.UpdateMultilingualGlossary]. Only the fields set are sent.
type UpdateMultilingualGlossaryOptions struct {
	// Name is the new name; "" leaves it unchanged.
	Name string
	// Dictionaries are merged into the glossary: each dictionary's entries are
	// merged into the dictionary of the same language pair, which is created if
	// missing. nil leaves the dictionaries unchanged.
	Dictionaries []MultilingualGlossaryDictionaryEntries
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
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
	Glossaries []MultilingualGlossaryInfo `json:"glossaries"`
}

type glossaryEntriesResponse struct {
	Dictionaries []dictionaryBody `json:"dictionaries"`
}

// glossaryPath returns the glossary's URL path, or an [*ArgumentError] for a nil
// glossary (also a nil *MultilingualGlossaryInfo) or one without an id.
func glossaryPath(glossary MultilingualGlossaryRef) (string, error) {
	if p, isPtr := glossary.(*MultilingualGlossaryInfo); isPtr && p == nil {
		glossary = nil
	}
	if glossary == nil || glossary.multilingualGlossaryID() == "" {
		return "", newArgumentError("glossary must not be empty")
	}
	return "/v3/glossaries/" + escapePath(glossary.multilingualGlossaryID()), nil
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
func tsvDictionary(d MultilingualGlossaryDictionaryEntries, requireEntries bool) (dictionaryBody, error) {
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
func (c *Client) CreateMultilingualGlossary(ctx context.Context, name string, dictionaries []MultilingualGlossaryDictionaryEntries, opts *CreateMultilingualGlossaryOptions) (MultilingualGlossaryInfo, error) {
	if name == "" {
		return MultilingualGlossaryInfo{}, newArgumentError("name must not be empty")
	}
	if len(dictionaries) == 0 {
		return MultilingualGlossaryInfo{}, newArgumentError("dictionaries must not be empty")
	}
	body := createGlossaryRequest{Name: name}
	for _, d := range dictionaries {
		db, err := tsvDictionary(d, true)
		if err != nil {
			return MultilingualGlossaryInfo{}, err
		}
		body.Dictionaries = append(body.Dictionaries, db)
	}
	return c.createGlossary(ctx, body, opts)
}

// CreateMultilingualGlossaryFromCSV creates a glossary with one dictionary whose
// entries are given as CSV (source term, target term per row). Retried like
// [Client.CreateMultilingualGlossary].
//
// It returns an [*ArgumentError] without sending a request for an empty name or
// language.
func (c *Client) CreateMultilingualGlossaryFromCSV(ctx context.Context, name, sourceLang, targetLang, csv string, opts *CreateMultilingualGlossaryOptions) (MultilingualGlossaryInfo, error) {
	if name == "" {
		return MultilingualGlossaryInfo{}, newArgumentError("name must not be empty")
	}
	db, err := csvDictionary(sourceLang, targetLang, csv)
	if err != nil {
		return MultilingualGlossaryInfo{}, err
	}
	return c.createGlossary(ctx, createGlossaryRequest{Name: name, Dictionaries: []dictionaryBody{db}}, opts)
}

func (c *Client) createGlossary(ctx context.Context, body createGlossaryRequest, opts *CreateMultilingualGlossaryOptions) (MultilingualGlossaryInfo, error) {
	var extra map[string]any
	if opts != nil {
		extra = opts.ExtraBodyParameters
	}
	var g MultilingualGlossaryInfo
	if err := c.sendJSON(ctx, http.MethodPost, "/v3/glossaries", body, extra, true, &g); err != nil {
		return MultilingualGlossaryInfo{}, err
	}
	return g, nil
}

// ListMultilingualGlossaries lists all glossaries and their metadata (without
// entries).
func (c *Client) ListMultilingualGlossaries(ctx context.Context) ([]MultilingualGlossaryInfo, error) {
	var w glossaryList
	if err := c.get(ctx, "/v3/glossaries", nil, &w); err != nil {
		return nil, err
	}
	return w.Glossaries, nil
}

// GetMultilingualGlossary fetches a glossary's metadata. It returns an
// [*ArgumentError] for a nil glossary or one without an id.
func (c *Client) GetMultilingualGlossary(ctx context.Context, glossary MultilingualGlossaryRef) (MultilingualGlossaryInfo, error) {
	path, err := glossaryPath(glossary)
	if err != nil {
		return MultilingualGlossaryInfo{}, err
	}
	var g MultilingualGlossaryInfo
	if err := c.get(ctx, path, nil, &g); err != nil {
		return MultilingualGlossaryInfo{}, err
	}
	return g, nil
}

// UpdateMultilingualGlossary changes a glossary's name and merges entries into
// its dictionaries (see [UpdateMultilingualGlossaryOptions]). Only the fields
// set are sent; with nil options the body is {}.
//
// It returns an [*ArgumentError] without sending a request for a nil glossary
// or one without an id, a dictionary with an empty language, or an invalid
// term.
func (c *Client) UpdateMultilingualGlossary(ctx context.Context, glossary MultilingualGlossaryRef, opts *UpdateMultilingualGlossaryOptions) (MultilingualGlossaryInfo, error) {
	var o UpdateMultilingualGlossaryOptions
	if opts != nil {
		o = *opts
	}
	body := updateGlossaryRequest{Name: o.Name}
	for _, d := range o.Dictionaries {
		db, err := tsvDictionary(d, false)
		if err != nil {
			return MultilingualGlossaryInfo{}, err
		}
		body.Dictionaries = append(body.Dictionaries, db)
	}
	return c.patchGlossary(ctx, glossary, body, o.ExtraBodyParameters)
}

// UpdateMultilingualGlossaryName renames a glossary. It returns an
// [*ArgumentError] without sending a request for a nil glossary or one without
// an id, or an empty name.
func (c *Client) UpdateMultilingualGlossaryName(ctx context.Context, glossary MultilingualGlossaryRef, name string, opts *BaseRequestOptions) (MultilingualGlossaryInfo, error) {
	if name == "" {
		return MultilingualGlossaryInfo{}, newArgumentError("name must not be empty")
	}
	return c.patchGlossary(ctx, glossary, updateGlossaryRequest{Name: name}, baseExtra(opts))
}

// UpdateMultilingualGlossaryDictionary merges the dictionary's entries into the
// glossary's dictionary of the same language pair, creating it if missing.
//
// It returns an [*ArgumentError] without sending a request for a nil glossary
// or one without an id, a dictionary without entries or with an empty language,
// or an invalid term.
func (c *Client) UpdateMultilingualGlossaryDictionary(ctx context.Context, glossary MultilingualGlossaryRef, dictionary MultilingualGlossaryDictionaryEntries, opts *BaseRequestOptions) (MultilingualGlossaryInfo, error) {
	db, err := tsvDictionary(dictionary, true)
	if err != nil {
		return MultilingualGlossaryInfo{}, err
	}
	return c.patchGlossary(ctx, glossary, updateGlossaryRequest{Dictionaries: []dictionaryBody{db}}, baseExtra(opts))
}

// UpdateMultilingualGlossaryDictionaryFromCSV merges CSV entries into the
// glossary's dictionary for the language pair, creating it if missing.
//
// It returns an [*ArgumentError] without sending a request for a nil glossary
// or one without an id, empty CSV content, or an empty language.
func (c *Client) UpdateMultilingualGlossaryDictionaryFromCSV(ctx context.Context, glossary MultilingualGlossaryRef, sourceLang, targetLang, csv string, opts *BaseRequestOptions) (MultilingualGlossaryInfo, error) {
	db, err := csvDictionaryNonEmpty(sourceLang, targetLang, csv)
	if err != nil {
		return MultilingualGlossaryInfo{}, err
	}
	return c.patchGlossary(ctx, glossary, updateGlossaryRequest{Dictionaries: []dictionaryBody{db}}, baseExtra(opts))
}

func (c *Client) patchGlossary(ctx context.Context, glossary MultilingualGlossaryRef, body updateGlossaryRequest, extra map[string]any) (MultilingualGlossaryInfo, error) {
	path, err := glossaryPath(glossary)
	if err != nil {
		return MultilingualGlossaryInfo{}, err
	}
	var g MultilingualGlossaryInfo
	if err := c.sendJSON(ctx, http.MethodPatch, path, body, extra, false, &g); err != nil {
		return MultilingualGlossaryInfo{}, err
	}
	return g, nil
}

// ReplaceMultilingualGlossaryDictionary replaces the entries of the glossary's
// dictionary for the language pair, creating it if missing.
//
// It returns an [*ArgumentError] without sending a request for a nil glossary
// or one without an id, a dictionary without entries or with an empty language,
// or an invalid term.
func (c *Client) ReplaceMultilingualGlossaryDictionary(ctx context.Context, glossary MultilingualGlossaryRef, dictionary MultilingualGlossaryDictionaryEntries, opts *ReplaceMultilingualGlossaryDictionaryOptions) (MultilingualGlossaryDictionaryInfo, error) {
	db, err := tsvDictionary(dictionary, true)
	if err != nil {
		return MultilingualGlossaryDictionaryInfo{}, err
	}
	return c.putDictionary(ctx, glossary, db, opts)
}

// ReplaceMultilingualGlossaryDictionaryFromCSV replaces the entries of the
// glossary's dictionary for the language pair with CSV entries, creating it if
// missing.
//
// It returns an [*ArgumentError] without sending a request for a nil glossary
// or one without an id, empty CSV content, or an empty language.
func (c *Client) ReplaceMultilingualGlossaryDictionaryFromCSV(ctx context.Context, glossary MultilingualGlossaryRef, sourceLang, targetLang, csv string, opts *ReplaceMultilingualGlossaryDictionaryOptions) (MultilingualGlossaryDictionaryInfo, error) {
	db, err := csvDictionaryNonEmpty(sourceLang, targetLang, csv)
	if err != nil {
		return MultilingualGlossaryDictionaryInfo{}, err
	}
	return c.putDictionary(ctx, glossary, db, opts)
}

func (c *Client) putDictionary(ctx context.Context, glossary MultilingualGlossaryRef, db dictionaryBody, opts *ReplaceMultilingualGlossaryDictionaryOptions) (MultilingualGlossaryDictionaryInfo, error) {
	path, err := glossaryPath(glossary)
	if err != nil {
		return MultilingualGlossaryDictionaryInfo{}, err
	}
	var extra map[string]any
	if opts != nil {
		extra = opts.ExtraBodyParameters
	}
	var info MultilingualGlossaryDictionaryInfo
	if err := c.sendJSON(ctx, http.MethodPut, path+"/dictionaries", db, extra, false, &info); err != nil {
		return MultilingualGlossaryDictionaryInfo{}, err
	}
	return info, nil
}

func csvDictionaryNonEmpty(sourceLang, targetLang, csv string) (dictionaryBody, error) {
	if csv == "" {
		return dictionaryBody{}, newArgumentError("CSV content must not be empty")
	}
	return csvDictionary(sourceLang, targetLang, csv)
}

func baseExtra(opts *BaseRequestOptions) map[string]any {
	if opts == nil {
		return nil
	}
	return opts.ExtraBodyParameters
}

// GetMultilingualGlossaryDictionaryEntries fetches the entries of the glossary's
// dictionary for the language pair. It returns an [*Error] matching
// [ErrNotFound] when the response holds no dictionary, and an [*ArgumentError]
// without sending a request for a nil glossary or one without an id, or an
// empty language.
func (c *Client) GetMultilingualGlossaryDictionaryEntries(ctx context.Context, glossary MultilingualGlossaryRef, sourceLang, targetLang string) (MultilingualGlossaryDictionaryEntries, error) {
	path, err := glossaryPath(glossary)
	if err != nil {
		return MultilingualGlossaryDictionaryEntries{}, err
	}
	if err := checkLanguagePair(sourceLang, targetLang); err != nil {
		return MultilingualGlossaryDictionaryEntries{}, err
	}
	var w glossaryEntriesResponse
	q := url.Values{"source_lang": {sourceLang}, "target_lang": {targetLang}}
	if err := c.get(ctx, path+"/entries", q, &w); err != nil {
		return MultilingualGlossaryDictionaryEntries{}, err
	}
	if len(w.Dictionaries) == 0 {
		return MultilingualGlossaryDictionaryEntries{}, &Error{
			Message: "glossary dictionary not found", kind: ErrNotFound,
		}
	}
	d := w.Dictionaries[0]
	entries, err := GlossaryEntriesFromTSV(d.Entries)
	if err != nil {
		return MultilingualGlossaryDictionaryEntries{}, decodeError(http.StatusOK, err.Error())
	}
	return MultilingualGlossaryDictionaryEntries{SourceLang: d.SourceLang, TargetLang: d.TargetLang, Entries: entries}, nil
}

// DeleteMultilingualGlossaryDictionary deletes the glossary's dictionary for
// the language pair. It returns an [*ArgumentError] without sending a request
// for a nil glossary or one without an id, or an empty language.
func (c *Client) DeleteMultilingualGlossaryDictionary(ctx context.Context, glossary MultilingualGlossaryRef, sourceLang, targetLang string) error {
	path, err := glossaryPath(glossary)
	if err != nil {
		return err
	}
	if err := checkLanguagePair(sourceLang, targetLang); err != nil {
		return err
	}
	q := url.Values{"source_lang": {sourceLang}, "target_lang": {targetLang}}
	return c.del(ctx, path+"/dictionaries", q)
}

// DeleteMultilingualGlossary deletes a glossary. It returns an [*ArgumentError]
// without sending a request for a nil glossary or one without an id.
func (c *Client) DeleteMultilingualGlossary(ctx context.Context, glossary MultilingualGlossaryRef) error {
	path, err := glossaryPath(glossary)
	if err != nil {
		return err
	}
	return c.del(ctx, path, nil)
}
