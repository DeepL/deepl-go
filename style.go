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
	// SourceLang scopes the instruction to a source language; nil when
	// absent.
	SourceLang *string `json:"source_language,omitempty"`
}

// CustomInstructionInput is a custom instruction to create with
// [Client.CreateStyleRule]. An empty SourceLang is not sent.
type CustomInstructionInput struct {
	Label      string `json:"label"`
	Prompt     string `json:"prompt"`
	SourceLang string `json:"source_language,omitempty"`
}

// StyleRule is a style rule list: named per-language conventions plus
// optional custom instructions. ConfiguredRules and CustomInstructions are nil
// when absent, as in a [Client.GetAllStyleRules] response without Detailed.
type StyleRule struct {
	ID                 StyleRuleID         `json:"style_id"`
	Name               string              `json:"name"`
	CreationTime       time.Time           `json:"creation_time"`
	UpdatedTime        time.Time           `json:"updated_time"`
	Lang               string              `json:"language"`
	Version            int                 `json:"version"`
	ConfiguredRules    ConfiguredRules     `json:"configured_rules,omitempty"`
	CustomInstructions []CustomInstruction `json:"custom_instructions,omitempty"`
}

type styleRuleList struct {
	StyleRules []StyleRule `json:"style_rules"`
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
type CreateStyleRuleOptions struct{}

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

func customInstructionBody(label, prompt, sourceLang string) (CustomInstructionInput, error) {
	if label == "" {
		return CustomInstructionInput{}, newArgumentError("label must not be empty")
	}
	if prompt == "" {
		return CustomInstructionInput{}, newArgumentError("prompt must not be empty")
	}
	return CustomInstructionInput{Label: label, Prompt: prompt, SourceLang: sourceLang}, nil
}

// GetAllStyleRules returns one page of the account's style rule lists (see
// [GetAllStyleRulesOptions]; nil for the API's defaults).
func (c *Client) GetAllStyleRules(ctx context.Context, opts *GetAllStyleRulesOptions, reqOpts ...RequestOption) ([]StyleRule, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return nil, err
	}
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
	if err := c.get(ctx, rc, "/v3/style_rules", q, &w); err != nil {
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
func (c *Client) CreateStyleRule(ctx context.Context, name, language string, configuredRules ConfiguredRules, customInstructions []CustomInstructionInput, opts *CreateStyleRuleOptions, reqOpts ...RequestOption) (StyleRule, error) {
	if name == "" {
		return StyleRule{}, newArgumentError("name must not be empty")
	}
	if language == "" {
		return StyleRule{}, newArgumentError("language must not be empty")
	}
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return StyleRule{}, err
	}
	body := createStyleRuleRequest{Name: name, Language: language, ConfiguredRules: configuredRules, CustomInstructions: customInstructions}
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
	path, err := styleRulePath(id)
	if err != nil {
		return StyleRule{}, err
	}
	rc, err := c.newRequestConfig(reqOpts)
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
	path, err := styleRulePath(id)
	if err != nil {
		return StyleRule{}, err
	}
	if name == "" {
		return StyleRule{}, newArgumentError("name must not be empty")
	}
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return StyleRule{}, err
	}
	var sr StyleRule
	if err := c.sendJSON(ctx, rc, http.MethodPatch, path, nameBody{Name: name}, false, &sr); err != nil {
		return StyleRule{}, err
	}
	return sr, nil
}

// UpdateStyleRuleConfiguredRules replaces all configured rules of a style rule
// list. The request body is the configuredRules map itself (nil sends {}), and
// [WithExtraBodyParameters] adds categories to it. It returns an
// [*ArgumentError] without sending a request for an empty id.
func (c *Client) UpdateStyleRuleConfiguredRules(ctx context.Context, id StyleRuleID, configuredRules ConfiguredRules, reqOpts ...RequestOption) (StyleRule, error) {
	path, err := styleRulePath(id)
	if err != nil {
		return StyleRule{}, err
	}
	if configuredRules == nil {
		configuredRules = ConfiguredRules{}
	}
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return StyleRule{}, err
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
	path, err := styleRulePath(id)
	if err != nil {
		return err
	}
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	return c.del(ctx, rc, path, nil)
}

// CreateStyleRuleCustomInstruction adds a custom instruction to a style rule
// list and returns it. sourceLang "" is not sent. As a create, it is
// retried only on 429 and on failures before the request was sent.
//
// It returns an [*ArgumentError] without sending a request for an empty id, or
// an empty label or prompt.
func (c *Client) CreateStyleRuleCustomInstruction(ctx context.Context, id StyleRuleID, label, prompt, sourceLang string, opts *CreateStyleRuleCustomInstructionOptions, reqOpts ...RequestOption) (CustomInstruction, error) {
	path, err := styleRulePath(id)
	if err != nil {
		return CustomInstruction{}, err
	}
	body, err := customInstructionBody(label, prompt, sourceLang)
	if err != nil {
		return CustomInstruction{}, err
	}
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return CustomInstruction{}, err
	}
	var ci CustomInstruction
	if err := c.sendJSON(ctx, rc, http.MethodPost, path+"/custom_instructions", body, true, &ci); err != nil {
		return CustomInstruction{}, err
	}
	return ci, nil
}

// GetStyleRuleCustomInstruction fetches a custom instruction of a style rule
// list. It returns an [*ArgumentError] without sending a request for an empty
// id.
func (c *Client) GetStyleRuleCustomInstruction(ctx context.Context, id StyleRuleID, instructionID CustomInstructionID, reqOpts ...RequestOption) (CustomInstruction, error) {
	path, err := customInstructionPath(id, instructionID)
	if err != nil {
		return CustomInstruction{}, err
	}
	rc, err := c.newRequestConfig(reqOpts)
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
// prompt and source language (sourceLang "" is not sent) and returns it.
//
// It returns an [*ArgumentError] without sending a request for an empty id, or
// an empty label or prompt.
func (c *Client) UpdateStyleRuleCustomInstruction(ctx context.Context, id StyleRuleID, instructionID CustomInstructionID, label, prompt, sourceLang string, opts *UpdateStyleRuleCustomInstructionOptions, reqOpts ...RequestOption) (CustomInstruction, error) {
	path, err := customInstructionPath(id, instructionID)
	if err != nil {
		return CustomInstruction{}, err
	}
	body, err := customInstructionBody(label, prompt, sourceLang)
	if err != nil {
		return CustomInstruction{}, err
	}
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return CustomInstruction{}, err
	}
	var ci CustomInstruction
	if err := c.sendJSON(ctx, rc, http.MethodPut, path, body, false, &ci); err != nil {
		return CustomInstruction{}, err
	}
	return ci, nil
}

// DeleteStyleRuleCustomInstruction deletes a custom instruction from a style
// rule list. It returns an [*ArgumentError] without sending a request for an
// empty id.
func (c *Client) DeleteStyleRuleCustomInstruction(ctx context.Context, id StyleRuleID, instructionID CustomInstructionID, reqOpts ...RequestOption) error {
	path, err := customInstructionPath(id, instructionID)
	if err != nil {
		return err
	}
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	return c.del(ctx, rc, path, nil)
}
