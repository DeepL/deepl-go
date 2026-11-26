package deepl_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	deepl "github.com/DeepLcom/deepl-go"
)

const (
	styleID       = "0c15f568-3e1c-446b-8281-e75d9855698e"
	instructionID = "11111111-2222-3333-4444-555555555555"
	styleJSON     = `{"style_id":"0c15f568-3e1c-446b-8281-e75d9855698e","name":"My Style","language":"en","version":4,"creation_time":"2025-04-02T13:31:45.405Z","updated_time":"2025-10-14T10:17:34.129Z","configured_rules":{"punctuation":{"quotation_mark":"use_guillemets"}},"custom_instructions":[{"id":"11111111-2222-3333-4444-555555555555","label":"Tone","prompt":"Use a warm, professional tone."}]}`
	styleBareJSON = `{"style_id":"0c15f568-3e1c-446b-8281-e75d9855698e","name":"My Style","language":"en","version":4,"creation_time":"2025-04-02T13:31:45.405Z","updated_time":"2025-10-14T10:17:34.129Z"}`
	instrJSON     = `{"id":"11111111-2222-3333-4444-555555555555","label":"Tone","prompt":"Use a warm tone.","source_language":"en"}`
	instrBareJSON = `{"id":"11111111-2222-3333-4444-555555555555","label":"Tone","prompt":"Use a warm tone."}`
)

var (
	wantStyleBare = deepl.StyleRuleInfo{
		StyleID:      styleID,
		Name:         "My Style",
		CreationTime: time.Date(2025, 4, 2, 13, 31, 45, 405_000_000, time.UTC),
		UpdatedTime:  time.Date(2025, 10, 14, 10, 17, 34, 129_000_000, time.UTC),
		Language:     "en",
		Version:      4,
	}
	wantStyle = func() deepl.StyleRuleInfo {
		s := wantStyleBare
		s.ConfiguredRules = deepl.ConfiguredRules{"punctuation": {"quotation_mark": "use_guillemets"}}
		s.CustomInstructions = []deepl.CustomInstruction{{ID: instructionID, Label: "Tone", Prompt: "Use a warm, professional tone."}}
		return s
	}()
	wantInstr     = deepl.CustomInstruction{ID: instructionID, Label: "Tone", Prompt: "Use a warm tone.", SourceLanguage: deepl.Ptr("en")}
	wantInstrBare = deepl.CustomInstruction{ID: instructionID, Label: "Tone", Prompt: "Use a warm tone."}
)

func assertStyle(t *testing.T, got, want deepl.StyleRuleInfo) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func assertInstruction(t *testing.T, got, want deepl.CustomInstruction) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCreateStyleRule(t *testing.T) {
	s := newStub(t, stubResponse{status: 201, body: styleJSON})
	sr, err := s.client().CreateStyleRule(context.Background(), "My Style", "en",
		deepl.ConfiguredRules{"punctuation": {"quotation_mark": "use_guillemets"}},
		[]deepl.CustomInstructionInput{{Label: "Tone", Prompt: "Be warm."}, {Label: "Fr", Prompt: "Be formal.", SourceLanguage: "fr"}},
		&deepl.CreateStyleRuleOptions{ExtraBodyParameters: map[string]any{"name": "Other", "beta": nil}})
	if err != nil {
		t.Fatal(err)
	}
	assertStyle(t, sr, wantStyle)
	assertRequest(t, s.only(), "POST", "/v3/style_rules", "",
		`{"name":"Other","language":"en","beta":null,"configured_rules":{"punctuation":{"quotation_mark":"use_guillemets"}},`+
			`"custom_instructions":[{"label":"Tone","prompt":"Be warm."},{"label":"Fr","prompt":"Be formal.","source_language":"fr"}]}`)
}

func TestCreateStyleRuleMinimal(t *testing.T) {
	s := newStub(t, stubResponse{status: 201, body: styleBareJSON})
	sr, err := s.client().CreateStyleRule(context.Background(), "My Style", "en", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertStyle(t, sr, wantStyleBare)
	assertRequest(t, s.only(), "POST", "/v3/style_rules", "", `{"name":"My Style","language":"en"}`)
}

func TestGetAllStyleRules(t *testing.T) {
	cases := []struct {
		name  string
		opts  *deepl.GetAllStyleRulesOptions
		query string
		resp  string
		want  deepl.StyleRuleInfo
	}{
		{"nil options", nil, "", styleBareJSON, wantStyleBare},
		{"all options", &deepl.GetAllStyleRulesOptions{Page: deepl.Ptr(2), PageSize: deepl.Ptr(25), Detailed: deepl.Ptr(true)},
			"page=2&page_size=25&detailed=true", styleJSON, wantStyle},
		{"zero values", &deepl.GetAllStyleRulesOptions{Page: deepl.Ptr(0), Detailed: deepl.Ptr(false)},
			"page=0&detailed=false", styleBareJSON, wantStyleBare},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(`{"style_rules":[`+tc.resp+`]}`))
			rules, err := s.client().GetAllStyleRules(context.Background(), tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if len(rules) != 1 {
				t.Fatalf("got %+v", rules)
			}
			assertStyle(t, rules[0], tc.want)
			assertRequest(t, s.only(), "GET", "/v3/style_rules", tc.query, "")
		})
	}
}

func TestGetStyleRule(t *testing.T) {
	for name, ref := range map[string]deepl.StyleRuleRef{
		"id": deepl.StyleRuleID(styleID), "object": wantStyleBare, "pointer": &wantStyleBare,
	} {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(styleJSON))
			sr, err := s.client().GetStyleRule(context.Background(), ref)
			if err != nil {
				t.Fatal(err)
			}
			assertStyle(t, sr, wantStyle)
			assertRequest(t, s.only(), "GET", "/v3/style_rules/"+styleID, "", "")
		})
	}
}

func TestStyleRuleIDIsEscaped(t *testing.T) {
	s := newStub(t, ok(styleJSON))
	if _, err := s.client().GetStyleRule(context.Background(), deepl.StyleRuleID("a b/c")); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "GET", "/v3/style_rules/a%20b%2Fc", "", "")
}

func TestUpdateStyleRuleName(t *testing.T) {
	s := newStub(t, ok(styleJSON))
	sr, err := s.client().UpdateStyleRuleName(context.Background(), wantStyleBare, "Renamed",
		&deepl.UpdateStyleRuleNameOptions{ExtraBodyParameters: map[string]any{"x": 1}})
	if err != nil {
		t.Fatal(err)
	}
	assertStyle(t, sr, wantStyle)
	assertRequest(t, s.only(), "PATCH", "/v3/style_rules/"+styleID, "", `{"name":"Renamed","x":1}`)
}

func TestUpdateStyleRuleConfiguredRules(t *testing.T) {
	path := "/v3/style_rules/" + styleID + "/configured_rules"
	rules := deepl.ConfiguredRules{"punctuation": {"quotation_mark": "use_guillemets"}, "dates_and_times": {"calendar_era": "use_bc_and_ad"}}
	t.Run("map is the body", func(t *testing.T) {
		s := newStub(t, ok(styleJSON))
		sr, err := s.client().UpdateStyleRuleConfiguredRules(context.Background(), deepl.StyleRuleID(styleID), rules, nil)
		if err != nil {
			t.Fatal(err)
		}
		assertStyle(t, sr, wantStyle)
		assertRequest(t, s.only(), "PUT", path, "",
			`{"punctuation":{"quotation_mark":"use_guillemets"},"dates_and_times":{"calendar_era":"use_bc_and_ad"}}`)
	})
	t.Run("extra parameters are further keys", func(t *testing.T) {
		s := newStub(t, ok(styleJSON))
		_, err := s.client().UpdateStyleRuleConfiguredRules(context.Background(), deepl.StyleRuleID(styleID), nil,
			&deepl.UpdateStyleRuleConfiguredRulesOptions{ExtraBodyParameters: map[string]any{"beta": map[string]any{"a": "b"}}})
		if err != nil {
			t.Fatal(err)
		}
		assertRequest(t, s.only(), "PUT", path, "", `{"beta":{"a":"b"}}`)
	})
}

func TestDeleteStyleRule(t *testing.T) {
	s := newStub(t, stubResponse{status: 204})
	if err := s.client().DeleteStyleRule(context.Background(), wantStyleBare); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "DELETE", "/v3/style_rules/"+styleID, "", "")
}

func TestCreateStyleRuleCustomInstruction(t *testing.T) {
	path := "/v3/style_rules/" + styleID + "/custom_instructions"
	cases := []struct {
		name, sourceLang, resp, body string
		opts                         *deepl.CreateStyleRuleCustomInstructionOptions
		want                         deepl.CustomInstruction
	}{
		{"with source language", "en", instrJSON, `{"label":"Tone","prompt":"Use a warm tone.","source_language":"en"}`, nil, wantInstr},
		{"without source language", "", instrBareJSON, `{"label":"Tone","prompt":"Use a warm tone."}`, nil, wantInstrBare},
		{"extra parameters", "", instrBareJSON, `{"label":"Tone","prompt":"Other","x":true}`,
			&deepl.CreateStyleRuleCustomInstructionOptions{ExtraBodyParameters: map[string]any{"prompt": "Other", "x": true}}, wantInstrBare},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, stubResponse{status: 201, body: tc.resp})
			ci, err := s.client().CreateStyleRuleCustomInstruction(context.Background(), deepl.StyleRuleID(styleID),
				"Tone", "Use a warm tone.", tc.sourceLang, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			assertInstruction(t, ci, tc.want)
			assertRequest(t, s.only(), "POST", path, "", tc.body)
		})
	}
}

func TestGetStyleRuleCustomInstruction(t *testing.T) {
	path := "/v3/style_rules/" + styleID + "/custom_instructions/" + instructionID
	for name, ref := range map[string]deepl.CustomInstructionRef{
		"id": deepl.CustomInstructionID(instructionID), "object": wantInstrBare, "pointer": &wantInstrBare,
	} {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(instrJSON))
			ci, err := s.client().GetStyleRuleCustomInstruction(context.Background(), wantStyleBare, ref)
			if err != nil {
				t.Fatal(err)
			}
			assertInstruction(t, ci, wantInstr)
			assertRequest(t, s.only(), "GET", path, "", "")
		})
	}
}

func TestUpdateStyleRuleCustomInstruction(t *testing.T) {
	path := "/v3/style_rules/" + styleID + "/custom_instructions/" + instructionID
	s := newStub(t, ok(instrBareJSON))
	ci, err := s.client().UpdateStyleRuleCustomInstruction(context.Background(), deepl.StyleRuleID(styleID),
		wantInstr, "Tone", "Use a warm tone.", "", &deepl.UpdateStyleRuleCustomInstructionOptions{ExtraBodyParameters: map[string]any{"x": "y"}})
	if err != nil {
		t.Fatal(err)
	}
	assertInstruction(t, ci, wantInstrBare)
	assertRequest(t, s.only(), "PUT", path, "", `{"label":"Tone","prompt":"Use a warm tone.","x":"y"}`)
}

func TestDeleteStyleRuleCustomInstruction(t *testing.T) {
	s := newStub(t, stubResponse{status: 204})
	err := s.client().DeleteStyleRuleCustomInstruction(context.Background(), deepl.StyleRuleID(styleID), deepl.CustomInstructionID(instructionID))
	if err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "DELETE", "/v3/style_rules/"+styleID+"/custom_instructions/"+instructionID, "", "")
}

// TestStyleRuleArgumentErrors has one case per argument error the methods
// return; none sends a request.
func TestStyleRuleArgumentErrors(t *testing.T) {
	ctx := context.Background()
	id := deepl.StyleRuleID(styleID)
	iid := deepl.CustomInstructionID(instructionID)
	noID := deepl.StyleRuleInfo{Name: "no id"}
	noInstrID := deepl.CustomInstruction{Label: "no id"}
	type call func(*deepl.Client) error
	create := func(name, lang string) call {
		return func(c *deepl.Client) error { _, err := c.CreateStyleRule(ctx, name, lang, nil, nil, nil); return err }
	}
	get := func(r deepl.StyleRuleRef) call {
		return func(c *deepl.Client) error { _, err := c.GetStyleRule(ctx, r); return err }
	}
	rename := func(r deepl.StyleRuleRef, name string) call {
		return func(c *deepl.Client) error { _, err := c.UpdateStyleRuleName(ctx, r, name, nil); return err }
	}
	rules := func(r deepl.StyleRuleRef) call {
		return func(c *deepl.Client) error {
			_, err := c.UpdateStyleRuleConfiguredRules(ctx, r, deepl.ConfiguredRules{}, nil)
			return err
		}
	}
	del := func(r deepl.StyleRuleRef) call {
		return func(c *deepl.Client) error { return c.DeleteStyleRule(ctx, r) }
	}
	createInstr := func(r deepl.StyleRuleRef, label, prompt string) call {
		return func(c *deepl.Client) error {
			_, err := c.CreateStyleRuleCustomInstruction(ctx, r, label, prompt, "", nil)
			return err
		}
	}
	getInstr := func(r deepl.StyleRuleRef, i deepl.CustomInstructionRef) call {
		return func(c *deepl.Client) error { _, err := c.GetStyleRuleCustomInstruction(ctx, r, i); return err }
	}
	updateInstr := func(r deepl.StyleRuleRef, i deepl.CustomInstructionRef, label, prompt string) call {
		return func(c *deepl.Client) error {
			_, err := c.UpdateStyleRuleCustomInstruction(ctx, r, i, label, prompt, "", nil)
			return err
		}
	}
	delInstr := func(r deepl.StyleRuleRef, i deepl.CustomInstructionRef) call {
		return func(c *deepl.Client) error { return c.DeleteStyleRuleCustomInstruction(ctx, r, i) }
	}

	cases := map[string]call{
		"Create: empty name":                   create("", "en"),
		"Create: empty language":               create("s", ""),
		"Get: nil style rule":                  get(nil),
		"Get: empty id":                        get(deepl.StyleRuleID("")),
		"Get: object without id":               get(noID),
		"Get: nil object pointer":              get((*deepl.StyleRuleInfo)(nil)),
		"UpdateName: empty id":                 rename(deepl.StyleRuleID(""), "n"),
		"UpdateName: empty name":               rename(id, ""),
		"UpdateConfiguredRules: empty id":      rules(noID),
		"Delete: empty id":                     del(deepl.StyleRuleID("")),
		"CreateInstruction: empty id":          createInstr(noID, "l", "p"),
		"CreateInstruction: empty label":       createInstr(id, "", "p"),
		"CreateInstruction: empty prompt":      createInstr(id, "l", ""),
		"GetInstruction: empty style id":       getInstr(deepl.StyleRuleID(""), iid),
		"GetInstruction: nil instruction":      getInstr(id, nil),
		"GetInstruction: empty instruction id": getInstr(id, deepl.CustomInstructionID("")),
		"GetInstruction: object without id":    getInstr(id, noInstrID),
		"GetInstruction: nil object pointer":   getInstr(id, (*deepl.CustomInstruction)(nil)),
		"UpdateInstruction: empty style id":    updateInstr(noID, iid, "l", "p"),
		"UpdateInstruction: empty instruction": updateInstr(id, deepl.CustomInstructionID(""), "l", "p"),
		"UpdateInstruction: empty label":       updateInstr(id, iid, "", "p"),
		"UpdateInstruction: empty prompt":      updateInstr(id, iid, "l", ""),
		"DeleteInstruction: empty style id":    delInstr(deepl.StyleRuleID(""), iid),
		"DeleteInstruction: empty instruction": delInstr(id, noInstrID),
	}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(styleJSON))
			var ae *deepl.ArgumentError
			if err := fn(s.client()); !errors.As(err, &ae) {
				t.Fatalf("err = %v, want *ArgumentError", err)
			}
			if s.count() != 0 {
				t.Errorf("requests = %d, want 0", s.count())
			}
		})
	}
}
