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

// Glossary is a glossary's metadata. Entries are fetched per dictionary with
// [Client.GetGlossaryDictionaryEntries].
type Glossary struct {
	ID           GlossaryID           `json:"glossary_id"`
	Name         string               `json:"name"`
	Dictionaries []GlossaryDictionary `json:"dictionaries"`
	CreationTime time.Time            `json:"creation_time"`
}

// GlossaryDictionaryEntries is one dictionary of a glossary with its entries.
//
// When sent, exactly one of Entries and CSV must be set: Entries go on the wire
// as TSV, CSV as given (source term, target term per row). When returned by
// [Client.GetGlossaryDictionaryEntries], Entries is set and CSV is empty.
type GlossaryDictionaryEntries struct {
	// SourceLang and TargetLang are the language codes of the dictionary.
	SourceLang string `json:"source_lang"`
	TargetLang string `json:"target_lang"`
	// Entries maps source terms to target terms.
	Entries GlossaryEntries `json:"entries"`
	// CSV holds the entries as CSV rows (source term, target term), as an
	// alternative to Entries when sending.
	CSV string `json:"csv"`
}

// CreateGlossaryOptions are the optional parameters of [Client.CreateGlossary].
type CreateGlossaryOptions struct{}

// ListGlossariesOptions are the optional parameters of [Client.ListGlossaries].
type ListGlossariesOptions struct{}

// UpdateGlossaryOptions are the changes of [Client.UpdateGlossary]. Only the
// fields set are sent.
type UpdateGlossaryOptions struct {
	// Name is the new name; "" leaves it unchanged.
	Name string
	// Dictionaries are merged into the glossary: each dictionary's entries are
	// merged into the dictionary of the same language pair, which is created if
	// missing. nil leaves the dictionaries unchanged.
	Dictionaries []GlossaryDictionaryEntries
}

// UpdateGlossaryNameOptions are the optional parameters of
// [Client.UpdateGlossaryName].
type UpdateGlossaryNameOptions struct{}

// UpdateGlossaryDictionaryOptions are the optional parameters of
// [Client.UpdateGlossaryDictionary].
type UpdateGlossaryDictionaryOptions struct{}

// ReplaceGlossaryDictionaryOptions are the optional parameters of
// [Client.ReplaceGlossaryDictionary].
type ReplaceGlossaryDictionaryOptions struct{}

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

// maxGlossaryEntriesResponse caps the response of the glossary entries
// endpoint, which carries up to 10 MiB of entries in JSON.
const maxGlossaryEntriesResponse = 64 * 1024 * 1024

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
		return newArgumentError("SourceLang must not be empty")
	}
	if targetLang == "" {
		return newArgumentError("TargetLang must not be empty")
	}
	return nil
}

// dictionary checks a dictionary and encodes its entries: Entries as TSV, or
// CSV as given. Exactly one of them must be set, unless allowEmpty is set: then
// a dictionary with neither is sent with empty TSV entries.
func (d GlossaryDictionaryEntries) dictionary(allowEmpty bool) (dictionaryBody, error) {
	if err := checkLanguagePair(d.SourceLang, d.TargetLang); err != nil {
		return dictionaryBody{}, err
	}
	switch {
	case len(d.Entries) > 0 && d.CSV != "":
		return dictionaryBody{}, newArgumentError("glossary dictionary must set only one of Entries and CSV")
	case d.CSV != "":
		return dictionaryBody{SourceLang: d.SourceLang, TargetLang: d.TargetLang, Entries: d.CSV, EntriesFormat: "csv"}, nil
	case len(d.Entries) == 0 && !allowEmpty:
		return dictionaryBody{}, newArgumentError("glossary dictionary must set one of Entries and CSV")
	}
	tsv, err := d.Entries.ToTSV()
	if err != nil {
		return dictionaryBody{}, err
	}
	return dictionaryBody{SourceLang: d.SourceLang, TargetLang: d.TargetLang, Entries: tsv, EntriesFormat: "tsv"}, nil
}

func dictionaryBodies(ds []GlossaryDictionaryEntries, allowEmpty bool) ([]dictionaryBody, error) {
	var bodies []dictionaryBody
	for _, d := range ds {
		db, err := d.dictionary(allowEmpty)
		if err != nil {
			return nil, err
		}
		bodies = append(bodies, db)
	}
	return bodies, nil
}

// CreateGlossary creates a glossary with one dictionary per language pair. As
// a create, it is retried only on 429 and on failures before the request was
// sent, so a retry never duplicates the glossary.
//
// It returns an [*ArgumentError] without sending a request for an empty name,
// no dictionaries, a dictionary with an empty language, a dictionary that sets
// neither or both of Entries and CSV, or an invalid term (see
// [GlossaryEntries.ToTSV]).
func (c *Client) CreateGlossary(ctx context.Context, name string, dictionaries []GlossaryDictionaryEntries, opts *CreateGlossaryOptions, reqOpts ...RequestOption) (Glossary, error) {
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
	bodies, err := dictionaryBodies(dictionaries, false)
	if err != nil {
		return Glossary{}, err
	}
	var g Glossary
	if err := c.sendJSON(ctx, rc, http.MethodPost, "/v3/glossaries", createGlossaryRequest{Name: name, Dictionaries: bodies}, true, &g); err != nil {
		return Glossary{}, err
	}
	return g, nil
}

// ListGlossaries lists all glossaries and their metadata (without entries).
func (c *Client) ListGlossaries(ctx context.Context, opts *ListGlossariesOptions, reqOpts ...RequestOption) ([]Glossary, error) {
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

// GetGlossary fetches a glossary's metadata. It returns an [*ArgumentError] for
// an empty id.
func (c *Client) GetGlossary(ctx context.Context, id GlossaryID, reqOpts ...RequestOption) (Glossary, error) {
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

// UpdateGlossary changes a glossary's name and merges entries into its
// dictionaries (see [UpdateGlossaryOptions]). Only the fields set are sent;
// with nil options the body is {}.
//
// It returns an [*ArgumentError] without sending a request for an empty id, a
// dictionary with an empty language, a dictionary that sets both Entries and
// CSV, or an invalid term. A dictionary that sets neither is sent with no
// entries, which creates the dictionary empty if it is missing.
func (c *Client) UpdateGlossary(ctx context.Context, id GlossaryID, opts *UpdateGlossaryOptions, reqOpts ...RequestOption) (Glossary, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return Glossary{}, err
	}
	var o UpdateGlossaryOptions
	if opts != nil {
		o = *opts
	}
	bodies, err := dictionaryBodies(o.Dictionaries, true)
	if err != nil {
		return Glossary{}, err
	}
	return c.patchGlossary(ctx, rc, id, updateGlossaryRequest{Name: o.Name, Dictionaries: bodies})
}

// UpdateGlossaryName renames a glossary. It returns an [*ArgumentError] without
// sending a request for an empty id or name.
func (c *Client) UpdateGlossaryName(ctx context.Context, id GlossaryID, name string, opts *UpdateGlossaryNameOptions, reqOpts ...RequestOption) (Glossary, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return Glossary{}, err
	}
	if name == "" {
		return Glossary{}, newArgumentError("name must not be empty")
	}
	return c.patchGlossary(ctx, rc, id, updateGlossaryRequest{Name: name})
}

// UpdateGlossaryDictionary merges the dictionary's entries into the glossary's
// dictionary of the same language pair, creating it if missing.
//
// It returns an [*ArgumentError] without sending a request for an empty id, a
// dictionary with an empty language, a dictionary that sets neither or both of
// Entries and CSV, or an invalid term.
func (c *Client) UpdateGlossaryDictionary(ctx context.Context, id GlossaryID, dictionary GlossaryDictionaryEntries, opts *UpdateGlossaryDictionaryOptions, reqOpts ...RequestOption) (Glossary, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return Glossary{}, err
	}
	db, err := dictionary.dictionary(false)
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

// ReplaceGlossaryDictionary replaces the entries of the glossary's dictionary
// for the language pair, creating it if missing.
//
// It returns an [*ArgumentError] without sending a request for an empty id, a
// dictionary with an empty language, a dictionary that sets neither or both of
// Entries and CSV, or an invalid term.
func (c *Client) ReplaceGlossaryDictionary(ctx context.Context, id GlossaryID, dictionary GlossaryDictionaryEntries, opts *ReplaceGlossaryDictionaryOptions, reqOpts ...RequestOption) (GlossaryDictionary, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return GlossaryDictionary{}, err
	}
	db, err := dictionary.dictionary(false)
	if err != nil {
		return GlossaryDictionary{}, err
	}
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

// GetGlossaryDictionaryEntries fetches the entries of the glossary's dictionary
// for the language pair. It returns an [*Error] matching [ErrNotFound] when the
// response holds no dictionary, and an [*ArgumentError] without sending a
// request for an empty id or language.
func (c *Client) GetGlossaryDictionaryEntries(ctx context.Context, id GlossaryID, pair LanguagePair, reqOpts ...RequestOption) (GlossaryDictionaryEntries, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return GlossaryDictionaryEntries{}, err
	}
	path, err := glossaryPath(id)
	if err != nil {
		return GlossaryDictionaryEntries{}, err
	}
	if err := checkLanguagePair(pair.SourceLang, pair.TargetLang); err != nil {
		return GlossaryDictionaryEntries{}, err
	}
	var w glossaryEntriesResponse
	q := url.Values{"source_lang": {pair.SourceLang}, "target_lang": {pair.TargetLang}}
	// The API allows 10 MiB of entries; JSON escaping of tabs and newlines can
	// double that.
	if err := c.doJSON(ctx, rc, apiRequest{method: http.MethodGet, path: path + "/entries", query: q, maxResponse: maxGlossaryEntriesResponse}, &w); err != nil {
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

// DeleteGlossaryDictionary deletes the glossary's dictionary for the language
// pair. It returns an [*ArgumentError] without sending a request for an empty
// id or language.
func (c *Client) DeleteGlossaryDictionary(ctx context.Context, id GlossaryID, pair LanguagePair, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	path, err := glossaryPath(id)
	if err != nil {
		return err
	}
	if err := checkLanguagePair(pair.SourceLang, pair.TargetLang); err != nil {
		return err
	}
	q := url.Values{"source_lang": {pair.SourceLang}, "target_lang": {pair.TargetLang}}
	return c.del(ctx, rc, path+"/dictionaries", q)
}

// DeleteGlossary deletes a glossary. It returns an [*ArgumentError] without
// sending a request for an empty id.
func (c *Client) DeleteGlossary(ctx context.Context, id GlossaryID, reqOpts ...RequestOption) error {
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
