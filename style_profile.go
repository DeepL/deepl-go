package deepl

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"time"
)

// StyleProfile bundles glossaries, style rule lists and translation memories
// under one id, usable as [TranslateTextOptions.StyleProfile].
type StyleProfile struct {
	StyleProfileID string `json:"style_profile_id"`
	Name           string `json:"name"`
	// Description is nil when the style profile has none.
	Description *string `json:"description,omitempty"`
	// Industry is nil when the style profile has none.
	Industry *string `json:"industry,omitempty"`
	// GlossaryIDs are the linked glossaries, highest priority first.
	GlossaryIDs []string `json:"glossary_ids"`
	// StyleRuleIDs are the linked style rule lists.
	StyleRuleIDs []string `json:"style_rule_ids"`
	// TranslationMemoryIDs are the linked translation memories.
	TranslationMemoryIDs []string `json:"translation_memory_ids"`
	// GlossaryPriorityOrderEnabled reports whether the order of GlossaryIDs
	// sets the glossaries' priority.
	GlossaryPriorityOrderEnabled bool      `json:"glossary_priority_order_enabled"`
	CreationTime                 time.Time `json:"creation_time"`
	UpdatedTime                  time.Time `json:"updated_time"`
}

type styleProfileList struct {
	StyleProfiles []StyleProfile `json:"style_profiles"`
}

// ListStyleProfilesOptions are the optional parameters of
// [Client.ListStyleProfiles]. Unset fields are not sent.
type ListStyleProfilesOptions struct {
	// Page is the 0-based page; the API defaults to 0.
	Page *int
	// PageSize is the number of style profiles per page; the API defaults to
	// 10 and caps it at 100.
	PageSize *int
}

// CreateStyleProfileOptions are the optional parameters of
// [Client.CreateStyleProfile]. nil fields are not sent; an empty string or an
// empty non-nil slice is sent as given. List elements are sent as given (a nil
// element as ""); the API validates them.
type CreateStyleProfileOptions struct {
	// Description is a free-text description.
	Description *string
	// Industry is the industry the style profile is written for.
	Industry *string
	// GlossaryIDs are the glossaries to link, by id or object, highest
	// priority first.
	GlossaryIDs []MultilingualGlossaryRef
	// StyleRuleIDs are the style rule lists to link, by id or object.
	StyleRuleIDs []StyleRuleRef
	// TranslationMemoryIDs are the translation memories to link, by id or
	// object.
	TranslationMemoryIDs []TranslationMemoryRef
	// GlossaryPriorityOrderEnabled makes the order of GlossaryIDs set the
	// glossaries' priority.
	GlossaryPriorityOrderEnabled *bool
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

// UpdateStyleProfileOptions are the fields [Client.UpdateStyleProfile]
// changes. nil fields (and Name "") are not sent and stay unchanged. Description
// or Industry set to "" clears it; a non-nil slice replaces the linked
// components of that kind in full, and an empty one unlinks all of them. List
// elements are sent as given (a nil element as ""); the API validates them.
type UpdateStyleProfileOptions struct {
	// Name is the new name; "" leaves it unchanged.
	Name string
	// Description is the new description; "" clears it.
	Description *string
	// Industry is the new industry; "" clears it.
	Industry *string
	// GlossaryIDs replace the linked glossaries, highest priority first.
	GlossaryIDs []MultilingualGlossaryRef
	// StyleRuleIDs replace the linked style rule lists.
	StyleRuleIDs []StyleRuleRef
	// TranslationMemoryIDs replace the linked translation memories.
	TranslationMemoryIDs []TranslationMemoryRef
	// GlossaryPriorityOrderEnabled makes the order of GlossaryIDs set the
	// glossaries' priority.
	GlossaryPriorityOrderEnabled *bool
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

type styleProfileRequest struct {
	Name                         string    `json:"name,omitempty"`
	Description                  *string   `json:"description,omitempty"`
	Industry                     *string   `json:"industry,omitempty"`
	GlossaryIDs                  *[]string `json:"glossary_ids,omitempty"`
	StyleRuleIDs                 *[]string `json:"style_rule_ids,omitempty"`
	TranslationMemoryIDs         *[]string `json:"translation_memory_ids,omitempty"`
	GlossaryPriorityOrderEnabled *bool     `json:"glossary_priority_order_enabled,omitempty"`
}

// refIDs maps refs to their ids: nil stays nil (not sent), an empty slice
// becomes an empty list, and a nil element (also a nil pointer) becomes "".
func refIDs[R any](refs []R, id func(R) string) *[]string {
	if refs == nil {
		return nil
	}
	ids := make([]string, len(refs))
	for i, r := range refs {
		if v := reflect.ValueOf(r); !v.IsValid() || (v.Kind() == reflect.Pointer && v.IsNil()) {
			continue
		}
		ids[i] = id(r)
	}
	return &ids
}

func newStyleProfileRequest(name string, description, industry *string, glossaries []MultilingualGlossaryRef,
	styleRules []StyleRuleRef, tms []TranslationMemoryRef, priority *bool) styleProfileRequest {
	return styleProfileRequest{
		Name:                         name,
		Description:                  description,
		Industry:                     industry,
		GlossaryIDs:                  refIDs(glossaries, MultilingualGlossaryRef.multilingualGlossaryID),
		StyleRuleIDs:                 refIDs(styleRules, StyleRuleRef.styleRuleID),
		TranslationMemoryIDs:         refIDs(tms, TranslationMemoryRef.translationMemoryID),
		GlossaryPriorityOrderEnabled: priority,
	}
}

// styleProfilePath returns the style profile's URL path, or an
// [*ArgumentError] for a nil style profile (also a nil *StyleProfile) or one
// without an id.
func styleProfilePath(styleProfile StyleProfileRef) (string, error) {
	if p, isPtr := styleProfile.(*StyleProfile); isPtr && p == nil {
		styleProfile = nil
	}
	if styleProfile == nil || styleProfile.styleProfileID() == "" {
		return "", newArgumentError("styleProfile must not be empty")
	}
	return "/v3/style_profiles/" + escapePath(styleProfile.styleProfileID()), nil
}

// ListStyleProfiles returns one page of the style profiles available to the
// account, newest first, including shared ones (see
// [ListStyleProfilesOptions]; nil for the API's defaults).
func (c *Client) ListStyleProfiles(ctx context.Context, opts *ListStyleProfilesOptions) ([]StyleProfile, error) {
	q := url.Values{}
	if opts != nil {
		if opts.Page != nil {
			q.Set("page", strconv.Itoa(*opts.Page))
		}
		if opts.PageSize != nil {
			q.Set("page_size", strconv.Itoa(*opts.PageSize))
		}
	}
	var w styleProfileList
	if err := c.get(ctx, "/v3/style_profiles", q, &w); err != nil {
		return nil, err
	}
	return w.StyleProfiles, nil
}

// CreateStyleProfile creates a style profile; only name is required (see
// [CreateStyleProfileOptions]). If any linked id cannot be used, the API
// rejects the request and creates nothing. As a create, it is retried only on
// 429 and on failures before the request was sent.
func (c *Client) CreateStyleProfile(ctx context.Context, name string, opts *CreateStyleProfileOptions) (StyleProfile, error) {
	var o CreateStyleProfileOptions
	if opts != nil {
		o = *opts
	}
	body := newStyleProfileRequest("", o.Description, o.Industry, o.GlossaryIDs, o.StyleRuleIDs,
		o.TranslationMemoryIDs, o.GlossaryPriorityOrderEnabled)
	// name is always sent, also when empty; the API rejects an empty one.
	req := struct {
		Name string `json:"name"`
		styleProfileRequest
	}{name, body}
	var sp StyleProfile
	if err := c.sendJSON(ctx, http.MethodPost, "/v3/style_profiles", req, o.ExtraBodyParameters, true, &sp); err != nil {
		return StyleProfile{}, err
	}
	return sp, nil
}

// GetStyleProfile fetches a style profile. It returns an [*ArgumentError]
// without sending a request for a nil style profile or one without an id.
func (c *Client) GetStyleProfile(ctx context.Context, styleProfile StyleProfileRef) (StyleProfile, error) {
	path, err := styleProfilePath(styleProfile)
	if err != nil {
		return StyleProfile{}, err
	}
	var sp StyleProfile
	if err := c.get(ctx, path, nil, &sp); err != nil {
		return StyleProfile{}, err
	}
	return sp, nil
}

// UpdateStyleProfile changes the fields set in opts (see
// [UpdateStyleProfileOptions]); with nil options the body is {} and nothing
// changes. It returns an [*ArgumentError] without sending a request for a nil
// style profile or one without an id.
func (c *Client) UpdateStyleProfile(ctx context.Context, styleProfile StyleProfileRef, opts *UpdateStyleProfileOptions) (StyleProfile, error) {
	path, err := styleProfilePath(styleProfile)
	if err != nil {
		return StyleProfile{}, err
	}
	var o UpdateStyleProfileOptions
	if opts != nil {
		o = *opts
	}
	body := newStyleProfileRequest(o.Name, o.Description, o.Industry, o.GlossaryIDs, o.StyleRuleIDs,
		o.TranslationMemoryIDs, o.GlossaryPriorityOrderEnabled)
	var sp StyleProfile
	if err := c.sendJSON(ctx, http.MethodPatch, path, body, o.ExtraBodyParameters, false, &sp); err != nil {
		return StyleProfile{}, err
	}
	return sp, nil
}

// DeleteStyleProfile deletes a style profile; the components it links are not
// deleted. It returns an [*ArgumentError] without sending a request for a nil
// style profile or one without an id.
func (c *Client) DeleteStyleProfile(ctx context.Context, styleProfile StyleProfileRef) error {
	path, err := styleProfilePath(styleProfile)
	if err != nil {
		return err
	}
	return c.del(ctx, path, nil)
}
