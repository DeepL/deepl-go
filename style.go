package deepl

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

// NewCustomInstruction is a custom instruction to add to or replace in a style
// rule list.
type NewCustomInstruction struct {
	// Label is a short human-readable label.
	Label string `json:"label"`
	// Prompt is the instruction text applied during translation.
	Prompt string `json:"prompt"`
	// SourceLanguage scopes the instruction to a source language, if set.
	SourceLanguage *string `json:"source_language,omitempty"`
}

type createStyleRuleRequest struct {
	Name               string                 `json:"name"`
	Language           string                 `json:"language"`
	ConfiguredRules    json.RawMessage        `json:"configured_rules,omitempty"`
	CustomInstructions []NewCustomInstruction `json:"custom_instructions,omitempty"`
}

type nameBody struct {
	Name string `json:"name"`
}

type configuredRulesRequest struct {
	ConfiguredRules json.RawMessage `json:"configured_rules"`
}

// StyleRuleOption configures a [Client.CreateStyleRule] call.
type StyleRuleOption func(*createStyleRuleRequest)

// WithConfiguredRules seeds the new list with an opaque configured_rules object.
func WithConfiguredRules(rules json.RawMessage) StyleRuleOption {
	return func(r *createStyleRuleRequest) { r.ConfiguredRules = rules }
}

// WithStyleCustomInstructions seeds the new list with custom instructions.
func WithStyleCustomInstructions(instructions ...NewCustomInstruction) StyleRuleOption {
	return func(r *createStyleRuleRequest) { r.CustomInstructions = instructions }
}

// CreateStyleRule creates a style rule list for language. As a create, it is
// retried only on 429 and on failures before the request was sent.
func (c *Client) CreateStyleRule(ctx context.Context, name, language string, opts ...StyleRuleOption) (StyleRule, error) {
	req := createStyleRuleRequest{Name: name, Language: language}
	for _, opt := range opts {
		opt(&req)
	}
	var sr StyleRule
	if err := c.sendJSON(ctx, http.MethodPost, "/v3/style_rules", req, nil, true, &sr); err != nil {
		return StyleRule{}, err
	}
	return sr, nil
}

// ListStyleRules lists style rule lists. With detailed, each carries its
// configured rules and custom instructions; otherwise only metadata.
func (c *Client) ListStyleRules(ctx context.Context, detailed bool) ([]StyleRule, error) {
	var q url.Values
	if detailed {
		q = url.Values{"detailed": {"true"}}
	}
	var w styleRuleList
	if err := c.get(ctx, "/v3/style_rules", q, &w); err != nil {
		return nil, err
	}
	return w.StyleRules, nil
}

// GetStyleRule fetches a single style rule list (with full detail) by ID.
func (c *Client) GetStyleRule(ctx context.Context, styleID string) (StyleRule, error) {
	var sr StyleRule
	if err := c.get(ctx, "/v3/style_rules/"+escapePath(styleID), nil, &sr); err != nil {
		return StyleRule{}, err
	}
	return sr, nil
}

// RenameStyleRule renames a style rule list (a PATCH of just its name).
func (c *Client) RenameStyleRule(ctx context.Context, styleID, name string) (StyleRule, error) {
	var sr StyleRule
	if err := c.sendJSON(ctx, http.MethodPatch, "/v3/style_rules/"+escapePath(styleID), nameBody{Name: name}, nil, false, &sr); err != nil {
		return StyleRule{}, err
	}
	return sr, nil
}

// DeleteStyleRule deletes a style rule list by ID.
func (c *Client) DeleteStyleRule(ctx context.Context, styleID string) error {
	return c.del(ctx, "/v3/style_rules/"+escapePath(styleID), nil)
}

// ReplaceConfiguredRules replaces all configured rules of a style rule list,
// returning the updated list.
func (c *Client) ReplaceConfiguredRules(ctx context.Context, styleID string, configuredRules json.RawMessage) (StyleRule, error) {
	var sr StyleRule
	body := configuredRulesRequest{ConfiguredRules: configuredRules}
	if err := c.sendJSON(ctx, http.MethodPut, "/v3/style_rules/"+escapePath(styleID)+"/configured_rules", body, nil, false, &sr); err != nil {
		return StyleRule{}, err
	}
	return sr, nil
}

// AddCustomInstruction adds a custom instruction to a style rule list, returning
// the updated list. As a create, it is retried only on 429 and on failures
// before the request was sent.
func (c *Client) AddCustomInstruction(ctx context.Context, styleID string, instruction NewCustomInstruction) (StyleRule, error) {
	var sr StyleRule
	if err := c.sendJSON(ctx, http.MethodPost, "/v3/style_rules/"+escapePath(styleID)+"/custom_instructions", instruction, nil, true, &sr); err != nil {
		return StyleRule{}, err
	}
	return sr, nil
}

// GetCustomInstruction fetches a single custom instruction by its ID.
func (c *Client) GetCustomInstruction(ctx context.Context, styleID, instructionID string) (CustomInstruction, error) {
	var ci CustomInstruction
	if err := c.get(ctx, "/v3/style_rules/"+escapePath(styleID)+"/custom_instructions/"+escapePath(instructionID), nil, &ci); err != nil {
		return CustomInstruction{}, err
	}
	return ci, nil
}

// ReplaceCustomInstruction replaces a custom instruction, returning the updated
// instruction.
func (c *Client) ReplaceCustomInstruction(ctx context.Context, styleID, instructionID string, instruction NewCustomInstruction) (CustomInstruction, error) {
	var ci CustomInstruction
	if err := c.sendJSON(ctx, http.MethodPut, "/v3/style_rules/"+escapePath(styleID)+"/custom_instructions/"+escapePath(instructionID), instruction, nil, false, &ci); err != nil {
		return CustomInstruction{}, err
	}
	return ci, nil
}

// DeleteCustomInstruction deletes a custom instruction from a style rule list.
func (c *Client) DeleteCustomInstruction(ctx context.Context, styleID, instructionID string) error {
	return c.del(ctx, "/v3/style_rules/"+escapePath(styleID)+"/custom_instructions/"+escapePath(instructionID), nil)
}
