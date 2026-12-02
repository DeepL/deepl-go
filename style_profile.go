package deepl

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// StyleProfile bundles glossaries, style rule lists and translation memories
// under one id, usable as [TranslateTextOptions.StyleProfileID].
type StyleProfile struct {
	ID   StyleProfileID `json:"style_profile_id"`
	Name string         `json:"name"`
	// Description is empty when the style profile has none.
	Description string `json:"description"`
	// Industry is empty when the style profile has none.
	Industry string `json:"industry"`
	// GlossaryIDs are the linked glossaries, highest priority first.
	GlossaryIDs []GlossaryID `json:"glossary_ids"`
	// StyleRuleIDs are the linked style rule lists.
	StyleRuleIDs []StyleRuleID `json:"style_rule_ids"`
	// TranslationMemoryIDs are the linked translation memories.
	TranslationMemoryIDs []TranslationMemoryID `json:"translation_memory_ids"`
	// GlossaryPriorityOrderEnabled reports whether the order of GlossaryIDs
	// sets the glossaries' priority.
	GlossaryPriorityOrderEnabled bool      `json:"glossary_priority_order_enabled"`
	CreationTime                 time.Time `json:"creation_time"`
	UpdatedTime                  time.Time `json:"updated_time"`
}

// StyleProfilesPage is one page of style profiles.
type StyleProfilesPage struct {
	StyleProfiles []StyleProfile `json:"style_profiles"`
	// TotalCount is the number of style profiles available to the account,
	// across all pages.
	TotalCount int `json:"total_count"`
}

// ListStyleProfilesOptions are the optional parameters of
// [Client.ListStyleProfiles]. Unset fields are not sent.
type ListStyleProfilesOptions struct {
	// Page is the 0-based page; 0 is not sent and is the API default.
	Page int
	// PageSize is the number of style profiles per page; 0 is not sent and
	// the API defaults to 10 and caps it at 100.
	PageSize int
}

// CreateStyleProfileOptions are the optional parameters of
// [Client.CreateStyleProfile]. Empty strings and nil pointers are not sent; an
// empty non-nil slice is sent as given.
type CreateStyleProfileOptions struct {
	// Description is a free-text description.
	Description string
	// Industry is the industry the style profile is written for.
	Industry string
	// GlossaryIDs are the glossaries to link, highest priority first.
	GlossaryIDs []GlossaryID
	// StyleRuleIDs are the style rule lists to link.
	StyleRuleIDs []StyleRuleID
	// TranslationMemoryIDs are the translation memories to link.
	TranslationMemoryIDs []TranslationMemoryID
	// GlossaryPriorityOrderEnabled makes the order of GlossaryIDs set the
	// glossaries' priority.
	GlossaryPriorityOrderEnabled *bool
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
	GlossaryIDs []GlossaryID
	// StyleRuleIDs replace the linked style rule lists.
	StyleRuleIDs []StyleRuleID
	// TranslationMemoryIDs replace the linked translation memories.
	TranslationMemoryIDs []TranslationMemoryID
	// GlossaryPriorityOrderEnabled makes the order of GlossaryIDs set the
	// glossaries' priority.
	GlossaryPriorityOrderEnabled *bool
}

type styleProfileRequest struct {
	Name                         string                 `json:"name,omitempty"`
	Description                  *string                `json:"description,omitempty"`
	Industry                     *string                `json:"industry,omitempty"`
	GlossaryIDs                  *[]GlossaryID          `json:"glossary_ids,omitempty"`
	StyleRuleIDs                 *[]StyleRuleID         `json:"style_rule_ids,omitempty"`
	TranslationMemoryIDs         *[]TranslationMemoryID `json:"translation_memory_ids,omitempty"`
	GlossaryPriorityOrderEnabled *bool                  `json:"glossary_priority_order_enabled,omitempty"`
}

// idsPtr keeps nil unset (not sent) and sends an empty slice as an empty list.
func idsPtr[T any](ids []T) *[]T {
	if ids == nil {
		return nil
	}
	return &ids
}

// optionalString maps "" to nil, so it is not sent.
func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func newStyleProfileRequest(name string, description, industry *string, glossaries []GlossaryID,
	styleRules []StyleRuleID, tms []TranslationMemoryID, priority *bool) styleProfileRequest {
	return styleProfileRequest{
		Name:                         name,
		Description:                  description,
		Industry:                     industry,
		GlossaryIDs:                  idsPtr(glossaries),
		StyleRuleIDs:                 idsPtr(styleRules),
		TranslationMemoryIDs:         idsPtr(tms),
		GlossaryPriorityOrderEnabled: priority,
	}
}

// styleProfilePath returns the style profile's URL path, or an
// [*ArgumentError] for an empty id.
func styleProfilePath(id StyleProfileID) (string, error) {
	if id == "" {
		return "", newArgumentError("style profile id must not be empty")
	}
	return "/v3/style_profiles/" + escapePath(string(id)), nil
}

// ListStyleProfiles returns one page of the style profiles available to the
// account, newest first, including shared ones (see
// [ListStyleProfilesOptions]; nil for the API's defaults).
func (c *Client) ListStyleProfiles(ctx context.Context, opts *ListStyleProfilesOptions, reqOpts ...RequestOption) (StyleProfilesPage, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return StyleProfilesPage{}, err
	}
	q := url.Values{}
	if opts != nil {
		if opts.Page != 0 {
			q.Set("page", strconv.Itoa(opts.Page))
		}
		if opts.PageSize != 0 {
			q.Set("page_size", strconv.Itoa(opts.PageSize))
		}
	}
	var page StyleProfilesPage
	if err := c.get(ctx, rc, "/v3/style_profiles", q, &page); err != nil {
		return StyleProfilesPage{}, err
	}
	return page, nil
}

// CreateStyleProfile creates a style profile; only name is required (see
// [CreateStyleProfileOptions]). If any linked id cannot be used, the API
// rejects the request and creates nothing. As a create, it is retried only on
// 429 and on failures before the request was sent. It returns an
// [*ArgumentError] without sending a request for an empty name.
func (c *Client) CreateStyleProfile(ctx context.Context, name string, opts *CreateStyleProfileOptions, reqOpts ...RequestOption) (StyleProfile, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return StyleProfile{}, err
	}
	if name == "" {
		return StyleProfile{}, newArgumentError("name must not be empty")
	}
	var o CreateStyleProfileOptions
	if opts != nil {
		o = *opts
	}
	body := newStyleProfileRequest("", optionalString(o.Description), optionalString(o.Industry), o.GlossaryIDs, o.StyleRuleIDs,
		o.TranslationMemoryIDs, o.GlossaryPriorityOrderEnabled)
	req := struct {
		Name string `json:"name"`
		styleProfileRequest
	}{name, body}
	var sp StyleProfile
	if err := c.sendJSON(ctx, rc, http.MethodPost, "/v3/style_profiles", req, true, &sp); err != nil {
		return StyleProfile{}, err
	}
	return sp, nil
}

// GetStyleProfile fetches a style profile. It returns an [*ArgumentError]
// without sending a request for an empty id.
func (c *Client) GetStyleProfile(ctx context.Context, id StyleProfileID, reqOpts ...RequestOption) (StyleProfile, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return StyleProfile{}, err
	}
	path, err := styleProfilePath(id)
	if err != nil {
		return StyleProfile{}, err
	}
	var sp StyleProfile
	if err := c.get(ctx, rc, path, nil, &sp); err != nil {
		return StyleProfile{}, err
	}
	return sp, nil
}

// UpdateStyleProfile changes the fields set in opts (see
// [UpdateStyleProfileOptions]); with nil options the body is {} and nothing
// changes. It returns an [*ArgumentError] without sending a request for an
// empty id.
func (c *Client) UpdateStyleProfile(ctx context.Context, id StyleProfileID, opts *UpdateStyleProfileOptions, reqOpts ...RequestOption) (StyleProfile, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return StyleProfile{}, err
	}
	path, err := styleProfilePath(id)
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
	if err := c.sendJSON(ctx, rc, http.MethodPatch, path, body, false, &sp); err != nil {
		return StyleProfile{}, err
	}
	return sp, nil
}

// DeleteStyleProfile deletes a style profile; the components it links are not
// deleted. It returns an [*ArgumentError] without sending a request for an
// empty id.
func (c *Client) DeleteStyleProfile(ctx context.Context, id StyleProfileID, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	path, err := styleProfilePath(id)
	if err != nil {
		return err
	}
	return c.del(ctx, rc, path, nil)
}
