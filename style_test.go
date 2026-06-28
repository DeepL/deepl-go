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
)

func TestStyleRuleCreate(t *testing.T) {
	c := stubClient(t, getFixture(t, "style_rule_create"))
	sr, err := c.CreateStyleRule(context.Background(), "My Style", "en",
		deepl.WithConfiguredRules(json.RawMessage(`{"spelling-and-grammar-v2":{}}`)))
	if err != nil {
		t.Fatal(err)
	}
	if sr.StyleID != styleID || sr.Version != 1 {
		t.Fatalf("got %+v", sr)
	}
}

func TestStyleRuleList(t *testing.T) {
	c := stubClient(t, getFixture(t, "style_rule_list"))
	rules, err := c.ListStyleRules(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || rules[0].Name != "My Style" {
		t.Fatalf("got %+v", rules)
	}
}

func TestStyleRuleGet(t *testing.T) {
	c := stubClient(t, getFixture(t, "style_rule_get"))
	sr, err := c.GetStyleRule(context.Background(), styleID)
	if err != nil {
		t.Fatal(err)
	}
	if sr.Version != 17 {
		t.Fatalf("got version %d, want 17", sr.Version)
	}
}

func TestStyleRuleRename(t *testing.T) {
	c := stubClient(t, getFixture(t, "style_rule_rename"))
	sr, err := c.RenameStyleRule(context.Background(), styleID, "Renamed Style")
	if err != nil {
		t.Fatal(err)
	}
	if sr.Name != "Renamed Style" {
		t.Fatalf("got %+v", sr)
	}
}

func TestStyleRuleDelete(t *testing.T) {
	c := stubClient(t, getFixture(t, "style_rule_delete"))
	if err := c.DeleteStyleRule(context.Background(), styleID); err != nil {
		t.Fatal(err)
	}
}

func TestStyleRuleReplaceConfigured(t *testing.T) {
	c := stubClient(t, getFixture(t, "style_rule_replace_configured"))
	rules := json.RawMessage(`{"punctuation-v2":{"quotation-mark-and-apostrophe":"use-curly-quotation-marks-and-apostrophes"}}`)
	sr, err := c.ReplaceConfiguredRules(context.Background(), styleID, rules)
	if err != nil {
		t.Fatal(err)
	}
	if sr.Version != 3 {
		t.Fatalf("got version %d, want 3", sr.Version)
	}
}

func TestCustomInstructionAdd(t *testing.T) {
	c := stubClient(t, getFixture(t, "custom_instruction_add"))
	sr, err := c.AddCustomInstruction(context.Background(), styleID, deepl.NewCustomInstruction{
		Label:  "Tone",
		Prompt: "Use a warm, professional tone.",
	})
	if err != nil {
		t.Fatal(err)
	}
	if sr.Version != 4 || len(sr.CustomInstructions) != 1 || sr.CustomInstructions[0].Label != "Tone" {
		t.Fatalf("got %+v", sr)
	}
}

func TestCustomInstructionGet(t *testing.T) {
	c := stubClient(t, getFixture(t, "custom_instruction_get"))
	ci, err := c.GetCustomInstruction(context.Background(), styleID, instructionID)
	if err != nil {
		t.Fatal(err)
	}
	if ci.SourceLanguage == nil || *ci.SourceLanguage != "en" {
		t.Fatalf("got %+v", ci)
	}
}

func TestCustomInstructionReplace(t *testing.T) {
	c := stubClient(t, getFixture(t, "custom_instruction_replace"))
	en := "en"
	ci, err := c.ReplaceCustomInstruction(context.Background(), styleID, instructionID, deepl.NewCustomInstruction{
		Label:          "Tone",
		Prompt:         "Use a confident, concise tone.",
		SourceLanguage: &en,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ci.Prompt != "Use a confident, concise tone." {
		t.Fatalf("got %+v", ci)
	}
}

func TestCustomInstructionDelete(t *testing.T) {
	c := stubClient(t, getFixture(t, "custom_instruction_delete"))
	if err := c.DeleteCustomInstruction(context.Background(), styleID, instructionID); err != nil {
		t.Fatal(err)
	}
}
