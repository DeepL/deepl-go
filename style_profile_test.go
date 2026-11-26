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
	profileID       = "3f1c9d0e-7a24-4b58-9c31-8f0e5d2a1b47"
	profileJSON     = `{"style_profile_id":"3f1c9d0e-7a24-4b58-9c31-8f0e5d2a1b47","name":"Legal, German","description":"Contract wording.","industry":"Legal","glossary_ids":["g1","g2"],"style_rule_ids":["s1"],"translation_memory_ids":["tm1"],"glossary_priority_order_enabled":true,"creation_time":"2026-04-01T16:34:25.223Z","updated_time":"2026-08-06T09:12:44.108Z"}`
	profileBareJSON = `{"style_profile_id":"3f1c9d0e-7a24-4b58-9c31-8f0e5d2a1b47","name":"Legal, German","glossary_ids":[],"style_rule_ids":[],"translation_memory_ids":[],"glossary_priority_order_enabled":false,"creation_time":"2026-04-01T16:34:25.223Z","updated_time":"2026-04-01T16:34:25.223Z"}`
)

var (
	wantProfileBare = deepl.StyleProfile{
		StyleProfileID:       profileID,
		Name:                 "Legal, German",
		GlossaryIDs:          []string{},
		StyleRuleIDs:         []string{},
		TranslationMemoryIDs: []string{},
		CreationTime:         time.Date(2026, 4, 1, 16, 34, 25, 223_000_000, time.UTC),
		UpdatedTime:          time.Date(2026, 4, 1, 16, 34, 25, 223_000_000, time.UTC),
	}
	wantProfile = deepl.StyleProfile{
		StyleProfileID:               profileID,
		Name:                         "Legal, German",
		Description:                  deepl.Ptr("Contract wording."),
		Industry:                     deepl.Ptr("Legal"),
		GlossaryIDs:                  []string{"g1", "g2"},
		StyleRuleIDs:                 []string{"s1"},
		TranslationMemoryIDs:         []string{"tm1"},
		GlossaryPriorityOrderEnabled: true,
		CreationTime:                 time.Date(2026, 4, 1, 16, 34, 25, 223_000_000, time.UTC),
		UpdatedTime:                  time.Date(2026, 8, 6, 9, 12, 44, 108_000_000, time.UTC),
	}
)

func assertProfile(t *testing.T, got, want deepl.StyleProfile) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestListStyleProfiles(t *testing.T) {
	cases := []struct {
		name  string
		opts  *deepl.ListStyleProfilesOptions
		query string
	}{
		{"nil options", nil, ""},
		{"page and page size", &deepl.ListStyleProfilesOptions{Page: deepl.Ptr(2), PageSize: deepl.Ptr(25)}, "page=2&page_size=25"},
		{"zero page", &deepl.ListStyleProfilesOptions{Page: deepl.Ptr(0)}, "page=0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(`{"style_profiles":[`+profileJSON+`,`+profileBareJSON+`],"total_count":2}`))
			profiles, err := s.client().ListStyleProfiles(context.Background(), tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(profiles, []deepl.StyleProfile{wantProfile, wantProfileBare}) {
				t.Fatalf("got %+v", profiles)
			}
			assertRequest(t, s.only(), "GET", "/v3/style_profiles", tc.query, "")
		})
	}
}

func TestCreateStyleProfile(t *testing.T) {
	cases := []struct {
		name string
		opts *deepl.CreateStyleProfileOptions
		resp string
		body string
		want deepl.StyleProfile
	}{
		{"name only", nil, profileBareJSON, `{"name":"Legal, German"}`, wantProfileBare},
		{"all options as ids and objects", &deepl.CreateStyleProfileOptions{
			Description:                  deepl.Ptr("Contract wording."),
			Industry:                     deepl.Ptr("Legal"),
			GlossaryIDs:                  []deepl.MultilingualGlossaryRef{deepl.GlossaryID("g1"), &deepl.MultilingualGlossaryInfo{GlossaryID: "g2"}},
			StyleRuleIDs:                 []deepl.StyleRuleRef{deepl.StyleRuleInfo{StyleID: "s1"}},
			TranslationMemoryIDs:         []deepl.TranslationMemoryRef{deepl.TranslationMemoryID("tm1")},
			GlossaryPriorityOrderEnabled: deepl.Ptr(true),
		}, profileJSON,
			`{"name":"Legal, German","description":"Contract wording.","industry":"Legal","glossary_ids":["g1","g2"],` +
				`"style_rule_ids":["s1"],"translation_memory_ids":["tm1"],"glossary_priority_order_enabled":true}`, wantProfile},
		{"empty values are sent", &deepl.CreateStyleProfileOptions{
			Description:                  deepl.Ptr(""),
			GlossaryIDs:                  []deepl.MultilingualGlossaryRef{},
			StyleRuleIDs:                 []deepl.StyleRuleRef{nil, (*deepl.StyleRuleInfo)(nil), deepl.StyleRuleID("")},
			GlossaryPriorityOrderEnabled: deepl.Ptr(false),
		}, profileBareJSON,
			`{"name":"Legal, German","description":"","glossary_ids":[],"style_rule_ids":["","",""],"glossary_priority_order_enabled":false}`, wantProfileBare},
		{"extra parameters", &deepl.CreateStyleProfileOptions{
			Industry:            deepl.Ptr("Legal"),
			ExtraBodyParameters: map[string]any{"name": "Other", "industry": nil, "beta": true},
		}, profileBareJSON, `{"name":"Other","industry":null,"beta":true}`, wantProfileBare},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, stubResponse{status: 201, body: tc.resp})
			sp, err := s.client().CreateStyleProfile(context.Background(), "Legal, German", tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			assertProfile(t, sp, tc.want)
			assertRequest(t, s.only(), "POST", "/v3/style_profiles", "", tc.body)
		})
	}
}

func TestGetStyleProfile(t *testing.T) {
	for name, ref := range map[string]deepl.StyleProfileRef{
		"id": deepl.StyleProfileID(profileID), "object": wantProfileBare, "pointer": &wantProfileBare,
	} {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(profileJSON))
			sp, err := s.client().GetStyleProfile(context.Background(), ref)
			if err != nil {
				t.Fatal(err)
			}
			assertProfile(t, sp, wantProfile)
			assertRequest(t, s.only(), "GET", "/v3/style_profiles/"+profileID, "", "")
		})
	}
}

func TestStyleProfileIDIsEscaped(t *testing.T) {
	s := newStub(t, ok(profileJSON))
	if _, err := s.client().GetStyleProfile(context.Background(), deepl.StyleProfileID("a b/c")); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "GET", "/v3/style_profiles/a%20b%2Fc", "", "")
}

func TestUpdateStyleProfile(t *testing.T) {
	cases := []struct {
		name string
		opts *deepl.UpdateStyleProfileOptions
		body string
	}{
		{"nil options", nil, `{}`},
		{"all fields", &deepl.UpdateStyleProfileOptions{
			Name:                         "Renamed",
			Description:                  deepl.Ptr("New."),
			Industry:                     deepl.Ptr("Legal"),
			GlossaryIDs:                  []deepl.MultilingualGlossaryRef{deepl.MultilingualGlossaryInfo{GlossaryID: "g2"}, deepl.GlossaryID("g1")},
			StyleRuleIDs:                 []deepl.StyleRuleRef{deepl.StyleRuleID("s1")},
			TranslationMemoryIDs:         []deepl.TranslationMemoryRef{&deepl.TranslationMemoryInfo{TranslationMemoryID: "tm1"}},
			GlossaryPriorityOrderEnabled: deepl.Ptr(true),
		}, `{"name":"Renamed","description":"New.","industry":"Legal","glossary_ids":["g2","g1"],"style_rule_ids":["s1"],` +
			`"translation_memory_ids":["tm1"],"glossary_priority_order_enabled":true}`},
		{"clear and unlink", &deepl.UpdateStyleProfileOptions{
			Description:          deepl.Ptr(""),
			Industry:             deepl.Ptr(""),
			GlossaryIDs:          []deepl.MultilingualGlossaryRef{},
			StyleRuleIDs:         []deepl.StyleRuleRef{},
			TranslationMemoryIDs: []deepl.TranslationMemoryRef{},
		}, `{"description":"","industry":"","glossary_ids":[],"style_rule_ids":[],"translation_memory_ids":[]}`},
		{"extra parameters", &deepl.UpdateStyleProfileOptions{
			Name:                "Renamed",
			ExtraBodyParameters: map[string]any{"name": "Other", "x": nil},
		}, `{"name":"Other","x":null}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(profileJSON))
			sp, err := s.client().UpdateStyleProfile(context.Background(), wantProfileBare, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			assertProfile(t, sp, wantProfile)
			assertRequest(t, s.only(), "PATCH", "/v3/style_profiles/"+profileID, "", tc.body)
		})
	}
}

func TestDeleteStyleProfile(t *testing.T) {
	s := newStub(t, stubResponse{status: 204})
	if err := s.client().DeleteStyleProfile(context.Background(), deepl.StyleProfileID(profileID)); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "DELETE", "/v3/style_profiles/"+profileID, "", "")
}

// TestStyleProfileArgumentErrors has one case per argument error the methods
// return; none sends a request.
func TestStyleProfileArgumentErrors(t *testing.T) {
	ctx := context.Background()
	noID := deepl.StyleProfile{Name: "no id"}
	type call func(*deepl.Client) error
	get := func(r deepl.StyleProfileRef) call {
		return func(c *deepl.Client) error { _, err := c.GetStyleProfile(ctx, r); return err }
	}
	update := func(r deepl.StyleProfileRef) call {
		return func(c *deepl.Client) error {
			_, err := c.UpdateStyleProfile(ctx, r, &deepl.UpdateStyleProfileOptions{Name: "n"})
			return err
		}
	}
	del := func(r deepl.StyleProfileRef) call {
		return func(c *deepl.Client) error { return c.DeleteStyleProfile(ctx, r) }
	}
	cases := map[string]call{
		"Get: nil style profile":    get(nil),
		"Get: empty id":             get(deepl.StyleProfileID("")),
		"Get: object without id":    get(noID),
		"Get: nil object pointer":   get((*deepl.StyleProfile)(nil)),
		"Update: empty id":          update(deepl.StyleProfileID("")),
		"Update: object without id": update(noID),
		"Delete: empty id":          del(deepl.StyleProfileID("")),
		"Delete: object without id": del(&noID),
	}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(profileJSON))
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
