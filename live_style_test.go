package deepl_test

import (
	"context"
	"errors"
	"testing"

	deepl "github.com/DeepL/deepl-go/v2"
)

// TestLiveStyleProfile runs one style profile flow: create, get, list, update,
// delete. Linking components is covered offline.
func TestLiveStyleProfile(t *testing.T) {
	c := liveClient(t)
	ctx := context.Background()
	name := runID + "-profile"
	sp, err := c.CreateStyleProfile(ctx, name, &deepl.CreateStyleProfileOptions{Description: deepl.Ptr("SDK test")})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteStyleProfile(ctx, sp.ID); err != nil && !errors.Is(err, deepl.ErrNotFound) {
			t.Errorf("cleanup: %v", err)
		}
	})
	if sp.ID == "" || sp.Name != name || sp.Description != "SDK test" || sp.CreationTime.IsZero() {
		t.Fatalf("create: got %+v", sp)
	}

	fetched, err := c.GetStyleProfile(ctx, sp.ID)
	if err != nil || fetched.ID != sp.ID || fetched.Name != name {
		t.Fatalf("get: %+v, %v", fetched, err)
	}

	all, err := c.ListStyleProfiles(ctx, &deepl.ListStyleProfilesOptions{PageSize: deepl.Ptr(100)})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	found := false
	for _, x := range all.StyleProfiles {
		found = found || x.ID == sp.ID
	}
	if !found {
		t.Errorf("list does not contain %s", sp.ID)
	}

	updated, err := c.UpdateStyleProfile(ctx, sp.ID,
		&deepl.UpdateStyleProfileOptions{Name: name + "-renamed", Description: deepl.Ptr("")})
	if err != nil || updated.Name != name+"-renamed" || updated.Description != "" {
		t.Fatalf("update: %+v, %v", updated, err)
	}

	if err := c.DeleteStyleProfile(ctx, sp.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
}

// TestLiveStyleRule runs one style rule flow: create with options, list, add,
// update and delete a custom instruction, delete.
func TestLiveStyleRule(t *testing.T) {
	c := liveClient(t)
	ctx := context.Background()
	name := runID + "-rule"
	sr, err := c.CreateStyleRule(ctx, name, "en", &deepl.CreateStyleRuleOptions{
		CustomInstructions: []deepl.CustomInstructionInput{{Label: "Tone", Prompt: "Be warm."}},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteStyleRule(ctx, sr.ID); err != nil && !errors.Is(err, deepl.ErrNotFound) {
			t.Errorf("cleanup: %v", err)
		}
	})
	if sr.ID == "" || sr.Name != name || len(sr.CustomInstructions) != 1 {
		t.Fatalf("create: got %+v", sr)
	}

	page, err := c.ListStyleRules(ctx, &deepl.ListStyleRulesOptions{PageSize: deepl.Ptr(100)})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	found := false
	for _, x := range page.StyleRules {
		found = found || x.ID == sr.ID
	}
	if !found {
		t.Errorf("list does not contain %s", sr.ID)
	}

	ci, err := c.CreateStyleRuleCustomInstruction(ctx, sr.ID, deepl.CustomInstructionInput{Label: "Fr", Prompt: "Be formal.", SourceLang: "fr"}, nil)
	if err != nil || ci.ID == "" || ci.SourceLang != "fr" {
		t.Fatalf("create instruction: %+v, %v", ci, err)
	}
	ci, err = c.UpdateStyleRuleCustomInstruction(ctx, sr.ID, ci.ID, deepl.CustomInstructionInput{Label: "Fr2", Prompt: "Be formal."}, nil)
	if err != nil || ci.Label != "Fr2" {
		t.Fatalf("update instruction: %+v, %v", ci, err)
	}
	if err := c.DeleteStyleRuleCustomInstruction(ctx, sr.ID, ci.ID); err != nil {
		t.Fatalf("delete instruction: %v", err)
	}
	if err := c.DeleteStyleRule(ctx, sr.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
}
