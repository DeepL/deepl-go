package deepl

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// ConfiguredRules are the configured rules of a style rule list: category to
// rule to value, with the API's snake_case keys. They are sent and returned as
// given; the SDK neither maps nor validates the keys.
type ConfiguredRules map[string]map[string]string

// CustomInstruction is a free-text directive within a style rule list.
type CustomInstruction struct {
	ID     CustomInstructionID `json:"id"`
	Label  string              `json:"label"`
	Prompt string              `json:"prompt"`
	// SourceLang scopes the instruction to a source language; empty when
	// absent.
	SourceLang string `json:"source_language"`
}

// CustomInstructionInput is a custom instruction to send with
// [Client.CreateStyleRule], [Client.CreateStyleRuleCustomInstruction] or
// [Client.UpdateStyleRuleCustomInstruction]. An empty SourceLang is not sent.
type CustomInstructionInput struct {
	Label      string `json:"label"`
	Prompt     string `json:"prompt"`
	SourceLang string `json:"source_language,omitempty"`
}

// StyleRule is a style rule list: named per-language conventions plus
// optional custom instructions. ConfiguredRules and CustomInstructions are nil
// when absent, as in a [Client.ListStyleRules] response without Detailed.
type StyleRule struct {
	ID                 StyleRuleID         `json:"style_id"`
	Name               string              `json:"name"`
	CreationTime       time.Time           `json:"creation_time"`
	UpdatedTime        time.Time           `json:"updated_time"`
	Lang               string              `json:"language"`
	Version            int                 `json:"version"`
	ConfiguredRules    ConfiguredRules     `json:"configured_rules"`
	CustomInstructions []CustomInstruction `json:"custom_instructions"`
}

// StyleRulesPage is one page of style rule lists.
type StyleRulesPage struct {
	StyleRules []StyleRule `json:"style_rules"`
}

// ListStyleRulesOptions are the optional parameters of
// [Client.ListStyleRules]. Unset fields are not sent.
type ListStyleRulesOptions struct {
	// Page is the 0-based page; 0 is not sent and is the API default.
	Page int
	// PageSize is the number of style rule lists per page; 0 is not sent and
	// the API defaults to 10.
	PageSize int
	// Detailed includes each list's configured rules and custom instructions;
	// false is not sent and is the API default.
	Detailed bool
}

// CreateStyleRuleOptions are the optional parameters of [Client.CreateStyleRule].
// Nil or empty fields are not sent.
type CreateStyleRuleOptions struct {
	// ConfiguredRules are the rules to configure.
	ConfiguredRules ConfiguredRules
	// CustomInstructions are the custom instructions to add.
	CustomInstructions []CustomInstructionInput
}

// UpdateStyleRuleNameOptions are the optional parameters of
// [Client.UpdateStyleRuleName].
type UpdateStyleRuleNameOptions struct{}

// CreateStyleRuleCustomInstructionOptions are the optional parameters of
// [Client.CreateStyleRuleCustomInstruction].
type CreateStyleRuleCustomInstructionOptions struct{}

// UpdateStyleRuleCustomInstructionOptions are the optional parameters of
// [Client.UpdateStyleRuleCustomInstruction].
type UpdateStyleRuleCustomInstructionOptions struct{}

type createStyleRuleRequest struct {
	Name               string                   `json:"name"`
	Language           string                   `json:"language"`
	ConfiguredRules    ConfiguredRules          `json:"configured_rules,omitempty"`
	CustomInstructions []CustomInstructionInput `json:"custom_instructions,omitempty"`
}

type nameBody struct {
	Name string `json:"name"`
}

// styleRulePath returns the style rule list's URL path, or an [*ArgumentError]
// for an empty id.
func styleRulePath(id StyleRuleID) (string, error) {
	if id == "" {
		return "", newArgumentError("style rule id must not be empty")
	}
	return "/v3/style_rules/" + escapePath(string(id)), nil
}

// customInstructionPath returns the custom instruction's URL path, or an
// [*ArgumentError] for an empty style rule or instruction id.
func customInstructionPath(styleRuleID StyleRuleID, id CustomInstructionID) (string, error) {
	path, err := styleRulePath(styleRuleID)
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", newArgumentError("custom instruction id must not be empty")
	}
	return path + "/custom_instructions/" + escapePath(string(id)), nil
}

func checkCustomInstruction(in CustomInstructionInput) error {
	if in.Label == "" {
		return newArgumentError("label must not be empty")
	}
	if in.Prompt == "" {
		return newArgumentError("prompt must not be empty")
	}
	return nil
}

// ListStyleRules returns one page of the account's style rule lists (see
// [ListStyleRulesOptions]; nil for the API's defaults).
func (c *Client) ListStyleRules(ctx context.Context, opts *ListStyleRulesOptions, reqOpts ...RequestOption) (StyleRulesPage, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return StyleRulesPage{}, err
	}
	q := url.Values{}
	if opts != nil {
		if opts.Page != 0 {
			q.Set("page", strconv.Itoa(opts.Page))
		}
		if opts.PageSize != 0 {
			q.Set("page_size", strconv.Itoa(opts.PageSize))
		}
		if opts.Detailed {
			q.Set("detailed", "true")
		}
	}
	var page StyleRulesPage
	if err := c.get(ctx, rc, "/v3/style_rules", q, &page); err != nil {
		return StyleRulesPage{}, err
	}
	return page, nil
}

// CreateStyleRule creates a style rule list for lang; the rules and custom
// instructions are optional (see [CreateStyleRuleOptions]). As a create, it is retried only on 429 and on failures before the request was
// sent.
//
// It returns an [*ArgumentError] without sending a request for an empty name
// or lang.
func (c *Client) CreateStyleRule(ctx context.Context, name, lang string, opts *CreateStyleRuleOptions, reqOpts ...RequestOption) (StyleRule, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return StyleRule{}, err
	}
	if name == "" {
		return StyleRule{}, newArgumentError("name must not be empty")
	}
	if lang == "" {
		return StyleRule{}, newArgumentError("lang must not be empty")
	}
	body := createStyleRuleRequest{Name: name, Language: lang}
	if opts != nil {
		body.ConfiguredRules = opts.ConfiguredRules
		body.CustomInstructions = opts.CustomInstructions
	}
	var sr StyleRule
	if err := c.sendJSON(ctx, rc, http.MethodPost, "/v3/style_rules", body, true, &sr); err != nil {
		return StyleRule{}, err
	}
	return sr, nil
}

// GetStyleRule fetches a style rule list with its configured rules and custom
// instructions. It returns an [*ArgumentError] without sending a request for
// an empty id.
func (c *Client) GetStyleRule(ctx context.Context, id StyleRuleID, reqOpts ...RequestOption) (StyleRule, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return StyleRule{}, err
	}
	path, err := styleRulePath(id)
	if err != nil {
		return StyleRule{}, err
	}
	var sr StyleRule
	if err := c.get(ctx, rc, path, nil, &sr); err != nil {
		return StyleRule{}, err
	}
	return sr, nil
}

// UpdateStyleRuleName renames a style rule list. It returns an
// [*ArgumentError] without sending a request for an empty id or name.
func (c *Client) UpdateStyleRuleName(ctx context.Context, id StyleRuleID, name string, opts *UpdateStyleRuleNameOptions, reqOpts ...RequestOption) (StyleRule, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return StyleRule{}, err
	}
	path, err := styleRulePath(id)
	if err != nil {
		return StyleRule{}, err
	}
	if name == "" {
		return StyleRule{}, newArgumentError("name must not be empty")
	}
	var sr StyleRule
	if err := c.sendJSON(ctx, rc, http.MethodPatch, path, nameBody{Name: name}, false, &sr); err != nil {
		return StyleRule{}, err
	}
	return sr, nil
}

// UpdateStyleRuleConfiguredRulesOptions are the optional parameters of
// [Client.UpdateStyleRuleConfiguredRules]. The API has none yet.
type UpdateStyleRuleConfiguredRulesOptions struct{}

// UpdateStyleRuleConfiguredRules replaces all configured rules of a style rule
// list. The request body is the configuredRules map itself (nil sends {}), and
// [WithExtraBodyParameters] adds categories to it. It returns an
// [*ArgumentError] without sending a request for an empty id.
func (c *Client) UpdateStyleRuleConfiguredRules(ctx context.Context, id StyleRuleID, configuredRules ConfiguredRules, opts *UpdateStyleRuleConfiguredRulesOptions, reqOpts ...RequestOption) (StyleRule, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return StyleRule{}, err
	}
	path, err := styleRulePath(id)
	if err != nil {
		return StyleRule{}, err
	}
	if configuredRules == nil {
		configuredRules = ConfiguredRules{}
	}
	var sr StyleRule
	if err := c.sendJSON(ctx, rc, http.MethodPut, path+"/configured_rules", configuredRules, false, &sr); err != nil {
		return StyleRule{}, err
	}
	return sr, nil
}

// DeleteStyleRule deletes a style rule list. It returns an [*ArgumentError]
// without sending a request for an empty id.
func (c *Client) DeleteStyleRule(ctx context.Context, id StyleRuleID, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	path, err := styleRulePath(id)
	if err != nil {
		return err
	}
	return c.del(ctx, rc, path, nil)
}

// CreateStyleRuleCustomInstruction adds a custom instruction to a style rule
// list and returns it (see [CustomInstructionInput]). As a create, it is
// retried only on 429 and on failures before the request was sent.
//
// It returns an [*ArgumentError] without sending a request for an empty id, or
// an empty label or prompt.
func (c *Client) CreateStyleRuleCustomInstruction(ctx context.Context, styleRuleID StyleRuleID, in CustomInstructionInput, opts *CreateStyleRuleCustomInstructionOptions, reqOpts ...RequestOption) (CustomInstruction, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return CustomInstruction{}, err
	}
	path, err := styleRulePath(styleRuleID)
	if err != nil {
		return CustomInstruction{}, err
	}
	if err := checkCustomInstruction(in); err != nil {
		return CustomInstruction{}, err
	}
	var ci CustomInstruction
	if err := c.sendJSON(ctx, rc, http.MethodPost, path+"/custom_instructions", in, true, &ci); err != nil {
		return CustomInstruction{}, err
	}
	return ci, nil
}

// GetStyleRuleCustomInstruction fetches a custom instruction of a style rule
// list. It returns an [*ArgumentError] without sending a request for an empty
// id.
func (c *Client) GetStyleRuleCustomInstruction(ctx context.Context, styleRuleID StyleRuleID, instructionID CustomInstructionID, reqOpts ...RequestOption) (CustomInstruction, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return CustomInstruction{}, err
	}
	path, err := customInstructionPath(styleRuleID, instructionID)
	if err != nil {
		return CustomInstruction{}, err
	}
	var ci CustomInstruction
	if err := c.get(ctx, rc, path, nil, &ci); err != nil {
		return CustomInstruction{}, err
	}
	return ci, nil
}

// UpdateStyleRuleCustomInstruction replaces a custom instruction's label,
// prompt and source language and returns it (see [CustomInstructionInput]).
//
// It returns an [*ArgumentError] without sending a request for an empty id, or
// an empty label or prompt.
func (c *Client) UpdateStyleRuleCustomInstruction(ctx context.Context, styleRuleID StyleRuleID, instructionID CustomInstructionID, in CustomInstructionInput, opts *UpdateStyleRuleCustomInstructionOptions, reqOpts ...RequestOption) (CustomInstruction, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return CustomInstruction{}, err
	}
	path, err := customInstructionPath(styleRuleID, instructionID)
	if err != nil {
		return CustomInstruction{}, err
	}
	if err := checkCustomInstruction(in); err != nil {
		return CustomInstruction{}, err
	}
	var ci CustomInstruction
	if err := c.sendJSON(ctx, rc, http.MethodPut, path, in, false, &ci); err != nil {
		return CustomInstruction{}, err
	}
	return ci, nil
}

// DeleteStyleRuleCustomInstruction deletes a custom instruction from a style
// rule list. It returns an [*ArgumentError] without sending a request for an
// empty id.
func (c *Client) DeleteStyleRuleCustomInstruction(ctx context.Context, styleRuleID StyleRuleID, instructionID CustomInstructionID, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	path, err := customInstructionPath(styleRuleID, instructionID)
	if err != nil {
		return err
	}
	return c.del(ctx, rc, path, nil)
}
