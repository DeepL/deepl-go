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
	ID     string `json:"id"`
	Label  string `json:"label"`
	Prompt string `json:"prompt"`
	// SourceLanguage scopes the instruction to a source language; nil when
	// absent.
	SourceLanguage *string `json:"source_language,omitempty"`
}

// CustomInstructionInput is a custom instruction to create with
// [Client.CreateStyleRule]. An empty SourceLanguage is not sent.
type CustomInstructionInput struct {
	Label          string `json:"label"`
	Prompt         string `json:"prompt"`
	SourceLanguage string `json:"source_language,omitempty"`
}

// StyleRuleInfo is a style rule list: named per-language conventions plus
// optional custom instructions. ConfiguredRules and CustomInstructions are nil
// when absent, as in a [Client.GetAllStyleRules] response without Detailed.
type StyleRuleInfo struct {
	StyleID            string              `json:"style_id"`
	Name               string              `json:"name"`
	CreationTime       time.Time           `json:"creation_time"`
	UpdatedTime        time.Time           `json:"updated_time"`
	Language           string              `json:"language"`
	Version            int                 `json:"version"`
	ConfiguredRules    ConfiguredRules     `json:"configured_rules,omitempty"`
	CustomInstructions []CustomInstruction `json:"custom_instructions,omitempty"`
}

type styleRuleList struct {
	StyleRules []StyleRuleInfo `json:"style_rules"`
}

// GetAllStyleRulesOptions are the optional parameters of
// [Client.GetAllStyleRules]. Unset fields are not sent.
type GetAllStyleRulesOptions struct {
	// Page is the 0-based page; the API defaults to 0.
	Page *int
	// PageSize is the number of style rule lists per page; the API defaults
	// to 10.
	PageSize *int
	// Detailed includes each list's configured rules and custom instructions.
	Detailed *bool
}

// CreateStyleRuleOptions are the optional parameters of [Client.CreateStyleRule].
type CreateStyleRuleOptions struct {
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

// UpdateStyleRuleNameOptions are the optional parameters of
// [Client.UpdateStyleRuleName].
type UpdateStyleRuleNameOptions struct {
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

// UpdateStyleRuleConfiguredRulesOptions are the optional parameters of
// [Client.UpdateStyleRuleConfiguredRules].
type UpdateStyleRuleConfiguredRulesOptions struct {
	// ExtraBodyParameters are added to the request body (the configured-rules
	// map) last as further keys, replacing a category with the same key; a nil
	// value is sent as null.
	ExtraBodyParameters map[string]any
}

// CreateStyleRuleCustomInstructionOptions are the optional parameters of
// [Client.CreateStyleRuleCustomInstruction].
type CreateStyleRuleCustomInstructionOptions struct {
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

// UpdateStyleRuleCustomInstructionOptions are the optional parameters of
// [Client.UpdateStyleRuleCustomInstruction].
type UpdateStyleRuleCustomInstructionOptions struct {
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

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
// for a nil style rule (also a nil *StyleRuleInfo) or one without an id.
func styleRulePath(styleRule StyleRuleRef) (string, error) {
	if p, isPtr := styleRule.(*StyleRuleInfo); isPtr && p == nil {
		styleRule = nil
	}
	if styleRule == nil || styleRule.styleRuleID() == "" {
		return "", newArgumentError("styleRule must not be empty")
	}
	return "/v3/style_rules/" + escapePath(styleRule.styleRuleID()), nil
}

// customInstructionPath returns the custom instruction's URL path, or an
// [*ArgumentError] for an empty style rule or instruction.
func customInstructionPath(styleRule StyleRuleRef, instruction CustomInstructionRef) (string, error) {
	path, err := styleRulePath(styleRule)
	if err != nil {
		return "", err
	}
	if p, isPtr := instruction.(*CustomInstruction); isPtr && p == nil {
		instruction = nil
	}
	if instruction == nil || instruction.customInstructionID() == "" {
		return "", newArgumentError("instruction must not be empty")
	}
	return path + "/custom_instructions/" + escapePath(instruction.customInstructionID()), nil
}

func customInstructionBody(label, prompt, sourceLanguage string) (CustomInstructionInput, error) {
	if label == "" {
		return CustomInstructionInput{}, newArgumentError("label must not be empty")
	}
	if prompt == "" {
		return CustomInstructionInput{}, newArgumentError("prompt must not be empty")
	}
	return CustomInstructionInput{Label: label, Prompt: prompt, SourceLanguage: sourceLanguage}, nil
}

// GetAllStyleRules returns one page of the account's style rule lists (see
// [GetAllStyleRulesOptions]; nil for the API's defaults).
func (c *Client) GetAllStyleRules(ctx context.Context, opts *GetAllStyleRulesOptions) ([]StyleRuleInfo, error) {
	q := url.Values{}
	if opts != nil {
		if opts.Page != nil {
			q.Set("page", strconv.Itoa(*opts.Page))
		}
		if opts.PageSize != nil {
			q.Set("page_size", strconv.Itoa(*opts.PageSize))
		}
		if opts.Detailed != nil {
			q.Set("detailed", strconv.FormatBool(*opts.Detailed))
		}
	}
	var w styleRuleList
	if err := c.get(ctx, "/v3/style_rules", q, &w); err != nil {
		return nil, err
	}
	return w.StyleRules, nil
}

// CreateStyleRule creates a style rule list for language. configuredRules and
// customInstructions are optional; nil or empty ones are not sent. As a
// create, it is retried only on 429 and on failures before the request was
// sent.
//
// It returns an [*ArgumentError] without sending a request for an empty name
// or language.
func (c *Client) CreateStyleRule(ctx context.Context, name, language string, configuredRules ConfiguredRules, customInstructions []CustomInstructionInput, opts *CreateStyleRuleOptions) (StyleRuleInfo, error) {
	if name == "" {
		return StyleRuleInfo{}, newArgumentError("name must not be empty")
	}
	if language == "" {
		return StyleRuleInfo{}, newArgumentError("language must not be empty")
	}
	var extra map[string]any
	if opts != nil {
		extra = opts.ExtraBodyParameters
	}
	body := createStyleRuleRequest{Name: name, Language: language, ConfiguredRules: configuredRules, CustomInstructions: customInstructions}
	var sr StyleRuleInfo
	if err := c.sendJSON(ctx, http.MethodPost, "/v3/style_rules", body, extra, true, &sr); err != nil {
		return StyleRuleInfo{}, err
	}
	return sr, nil
}

// GetStyleRule fetches a style rule list with its configured rules and custom
// instructions. It returns an [*ArgumentError] without sending a request for a
// nil style rule or one without an id.
func (c *Client) GetStyleRule(ctx context.Context, styleRule StyleRuleRef) (StyleRuleInfo, error) {
	path, err := styleRulePath(styleRule)
	if err != nil {
		return StyleRuleInfo{}, err
	}
	var sr StyleRuleInfo
	if err := c.get(ctx, path, nil, &sr); err != nil {
		return StyleRuleInfo{}, err
	}
	return sr, nil
}

// UpdateStyleRuleName renames a style rule list. It returns an
// [*ArgumentError] without sending a request for a nil style rule or one
// without an id, or an empty name.
func (c *Client) UpdateStyleRuleName(ctx context.Context, styleRule StyleRuleRef, name string, opts *UpdateStyleRuleNameOptions) (StyleRuleInfo, error) {
	path, err := styleRulePath(styleRule)
	if err != nil {
		return StyleRuleInfo{}, err
	}
	if name == "" {
		return StyleRuleInfo{}, newArgumentError("name must not be empty")
	}
	var extra map[string]any
	if opts != nil {
		extra = opts.ExtraBodyParameters
	}
	var sr StyleRuleInfo
	if err := c.sendJSON(ctx, http.MethodPatch, path, nameBody{Name: name}, extra, false, &sr); err != nil {
		return StyleRuleInfo{}, err
	}
	return sr, nil
}

// UpdateStyleRuleConfiguredRules replaces all configured rules of a style rule
// list. The request body is the configuredRules map itself (nil sends {}). It
// returns an [*ArgumentError] without sending a request for a nil style rule or
// one without an id.
func (c *Client) UpdateStyleRuleConfiguredRules(ctx context.Context, styleRule StyleRuleRef, configuredRules ConfiguredRules, opts *UpdateStyleRuleConfiguredRulesOptions) (StyleRuleInfo, error) {
	path, err := styleRulePath(styleRule)
	if err != nil {
		return StyleRuleInfo{}, err
	}
	if configuredRules == nil {
		configuredRules = ConfiguredRules{}
	}
	var extra map[string]any
	if opts != nil {
		extra = opts.ExtraBodyParameters
	}
	var sr StyleRuleInfo
	if err := c.sendJSON(ctx, http.MethodPut, path+"/configured_rules", configuredRules, extra, false, &sr); err != nil {
		return StyleRuleInfo{}, err
	}
	return sr, nil
}

// DeleteStyleRule deletes a style rule list. It returns an [*ArgumentError]
// without sending a request for a nil style rule or one without an id.
func (c *Client) DeleteStyleRule(ctx context.Context, styleRule StyleRuleRef) error {
	path, err := styleRulePath(styleRule)
	if err != nil {
		return err
	}
	return c.del(ctx, path, nil)
}

// CreateStyleRuleCustomInstruction adds a custom instruction to a style rule
// list and returns it. sourceLanguage "" is not sent. As a create, it is
// retried only on 429 and on failures before the request was sent.
//
// It returns an [*ArgumentError] without sending a request for a nil style rule
// or one without an id, or an empty label or prompt.
func (c *Client) CreateStyleRuleCustomInstruction(ctx context.Context, styleRule StyleRuleRef, label, prompt, sourceLanguage string, opts *CreateStyleRuleCustomInstructionOptions) (CustomInstruction, error) {
	path, err := styleRulePath(styleRule)
	if err != nil {
		return CustomInstruction{}, err
	}
	body, err := customInstructionBody(label, prompt, sourceLanguage)
	if err != nil {
		return CustomInstruction{}, err
	}
	var extra map[string]any
	if opts != nil {
		extra = opts.ExtraBodyParameters
	}
	var ci CustomInstruction
	if err := c.sendJSON(ctx, http.MethodPost, path+"/custom_instructions", body, extra, true, &ci); err != nil {
		return CustomInstruction{}, err
	}
	return ci, nil
}

// GetStyleRuleCustomInstruction fetches a custom instruction of a style rule
// list. It returns an [*ArgumentError] without sending a request for a nil
// style rule or instruction, or one without an id.
func (c *Client) GetStyleRuleCustomInstruction(ctx context.Context, styleRule StyleRuleRef, instruction CustomInstructionRef) (CustomInstruction, error) {
	path, err := customInstructionPath(styleRule, instruction)
	if err != nil {
		return CustomInstruction{}, err
	}
	var ci CustomInstruction
	if err := c.get(ctx, path, nil, &ci); err != nil {
		return CustomInstruction{}, err
	}
	return ci, nil
}

// UpdateStyleRuleCustomInstruction replaces a custom instruction's label,
// prompt and source language (sourceLanguage "" is not sent) and returns it.
//
// It returns an [*ArgumentError] without sending a request for a nil style rule
// or instruction, one without an id, or an empty label or prompt.
func (c *Client) UpdateStyleRuleCustomInstruction(ctx context.Context, styleRule StyleRuleRef, instruction CustomInstructionRef, label, prompt, sourceLanguage string, opts *UpdateStyleRuleCustomInstructionOptions) (CustomInstruction, error) {
	path, err := customInstructionPath(styleRule, instruction)
	if err != nil {
		return CustomInstruction{}, err
	}
	body, err := customInstructionBody(label, prompt, sourceLanguage)
	if err != nil {
		return CustomInstruction{}, err
	}
	var extra map[string]any
	if opts != nil {
		extra = opts.ExtraBodyParameters
	}
	var ci CustomInstruction
	if err := c.sendJSON(ctx, http.MethodPut, path, body, extra, false, &ci); err != nil {
		return CustomInstruction{}, err
	}
	return ci, nil
}

// DeleteStyleRuleCustomInstruction deletes a custom instruction from a style
// rule list. It returns an [*ArgumentError] without sending a request for a nil
// style rule or instruction, or one without an id.
func (c *Client) DeleteStyleRuleCustomInstruction(ctx context.Context, styleRule StyleRuleRef, instruction CustomInstructionRef) error {
	path, err := customInstructionPath(styleRule, instruction)
	if err != nil {
		return err
	}
	return c.del(ctx, path, nil)
}
