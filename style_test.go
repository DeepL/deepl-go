package deepl_test

import (
	"context"
	"encoding/json"
	"testing"

	deepl "github.com/DeepLcom/deepl-go"
)

const (
	styleID       = "0c15f568-3e1c-446b-8281-e75d9855698e"
	instructionID = "11111111-2222-3333-4444-555555555555"
	styleJSON     = `{"style_id":"0c15f568-3e1c-446b-8281-e75d9855698e","name":"My Style","language":"en","version":4,"creation_time":"2025-04-02T13:31:45.405Z","updated_time":"2025-10-14T10:17:34.129Z","configured_rules":{"spelling-and-grammar-v2":{}},"custom_instructions":[{"id":"11111111-2222-3333-4444-555555555555","label":"Tone","prompt":"Use a warm, professional tone."}]}`
	instrJSON     = `{"id":"11111111-2222-3333-4444-555555555555","label":"Tone","prompt":"Use a warm tone.","source_language":"en"}`
)

func TestCreateStyleRule(t *testing.T) {
	s := newStub(t, stubResponse{status: 201, body: styleJSON})
	sr, err := s.client().CreateStyleRule(context.Background(), "My Style", "en",
		deepl.WithConfiguredRules(json.RawMessage(`{"spelling-and-grammar-v2":{}}`)))
	if err != nil {
		t.Fatal(err)
	}
	if sr.StyleID != styleID || sr.Version != 4 || len(sr.CustomInstructions) != 1 {
		t.Fatalf("got %+v", sr)
	}
	assertRequest(t, s.only(), "POST", "/v3/style_rules", "",
		`{"name":"My Style","language":"en","configured_rules":{"spelling-and-grammar-v2":{}}}`)
}

func TestListStyleRules(t *testing.T) {
	for _, detailed := range []bool{false, true} {
		s := newStub(t, ok(`{"style_rules":[`+styleJSON+`]}`))
		rules, err := s.client().ListStyleRules(context.Background(), detailed)
		if err != nil {
			t.Fatal(err)
		}
		if len(rules) != 1 || rules[0].Name != "My Style" {
			t.Fatalf("got %+v", rules)
		}
		query := ""
		if detailed {
			query = "detailed=true"
		}
		assertRequest(t, s.only(), "GET", "/v3/style_rules", query, "")
	}
}

func TestStyleRuleByID(t *testing.T) {
	ctx := context.Background()
	path := "/v3/style_rules/" + styleID
	instrPath := path + "/custom_instructions/" + instructionID
	cases := []struct {
		name, method, path, body, resp string
		call                           func(c *deepl.Client) error
	}{
		{"get", "GET", path, "", styleJSON, func(c *deepl.Client) error {
			_, err := c.GetStyleRule(ctx, styleID)
			return err
		}},
		{"rename", "PATCH", path, `{"name":"Renamed"}`, styleJSON, func(c *deepl.Client) error {
			_, err := c.RenameStyleRule(ctx, styleID, "Renamed")
			return err
		}},
		{"delete", "DELETE", path, "", "", func(c *deepl.Client) error {
			return c.DeleteStyleRule(ctx, styleID)
		}},
		{"replace_configured", "PUT", path + "/configured_rules", `{"configured_rules":{"punctuation-v2":{"a":"b"}}}`, styleJSON, func(c *deepl.Client) error {
			_, err := c.ReplaceConfiguredRules(ctx, styleID, json.RawMessage(`{"punctuation-v2":{"a":"b"}}`))
			return err
		}},
		{"add_instruction", "POST", path + "/custom_instructions", `{"label":"Tone","prompt":"Use a warm tone."}`, styleJSON, func(c *deepl.Client) error {
			_, err := c.AddCustomInstruction(ctx, styleID, deepl.NewCustomInstruction{Label: "Tone", Prompt: "Use a warm tone."})
			return err
		}},
		{"get_instruction", "GET", instrPath, "", instrJSON, func(c *deepl.Client) error {
			ci, err := c.GetCustomInstruction(ctx, styleID, instructionID)
			if err == nil && (ci.SourceLanguage == nil || *ci.SourceLanguage != "en") {
				t.Errorf("got %+v", ci)
			}
			return err
		}},
		{"replace_instruction", "PUT", instrPath, `{"label":"Tone","prompt":"Use a warm tone.","source_language":"en"}`, instrJSON, func(c *deepl.Client) error {
			_, err := c.ReplaceCustomInstruction(ctx, styleID, instructionID,
				deepl.NewCustomInstruction{Label: "Tone", Prompt: "Use a warm tone.", SourceLanguage: deepl.Ptr("en")})
			return err
		}},
		{"delete_instruction", "DELETE", instrPath, "", "", func(c *deepl.Client) error {
			return c.DeleteCustomInstruction(ctx, styleID, instructionID)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := stubResponse{status: 204}
			if tc.resp != "" {
				resp = ok(tc.resp)
			}
			s := newStub(t, resp)
			if err := tc.call(s.client()); err != nil {
				t.Fatal(err)
			}
			assertRequest(t, s.only(), tc.method, tc.path, "", tc.body)
		})
	}
}
