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
	if sp.ID == "" || sp.Name != name || sp.Description == nil || *sp.Description != "SDK test" || sp.CreationTime.IsZero() {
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
	for _, x := range all {
		found = found || x.ID == sp.ID
	}
	if !found {
		t.Errorf("list does not contain %s", sp.ID)
	}

	updated, err := c.UpdateStyleProfile(ctx, deepl.StyleProfileID(sp.ID),
		&deepl.UpdateStyleProfileOptions{Name: name + "-renamed", Description: deepl.Ptr("")})
	if err != nil || updated.Name != name+"-renamed" || updated.Description != nil {
		t.Fatalf("update: %+v, %v", updated, err)
	}

	if err := c.DeleteStyleProfile(ctx, sp.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
}
