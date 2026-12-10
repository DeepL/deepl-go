package deepl_test

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

func TestResponseModelsRoundTripThroughJSON(t *testing.T) {
	d1 := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	ts := time.Date(2026, 8, 6, 15, 4, 25, 223000000, time.UTC)
	usage := deepl.AdminUsageBreakdown{TotalCharacters: 10, TextTranslationCharacters: 4, DocumentTranslationCharacters: 3, TextImprovementCharacters: 3, SpeechToTextMinutes: 1.5, SpeechToSpeechMinutes: 2.5}

	cases := map[string]any{
		"Usage": deepl.Usage{
			Character:             &deepl.UsageDetail{Count: 1, Limit: 10},
			APIKeyCharacter:       &deepl.UsageDetail{Count: 2, Limit: 20},
			SpeechToTextMinutes:   &deepl.UsageDetail{Count: 3, Limit: 30},
			SpeechToSpeechMinutes: &deepl.UsageDetail{Count: 4, Limit: 40},
			Products:              []deepl.UsageProduct{{ProductType: "translate", BillingUnit: "characters", APIKeyUnitCount: 1, AccountUnitCount: 2}},
			StartTime:             d1, EndTime: d2,
		},
		"TextResult": deepl.TextResult{Text: "Hallo", DetectedSourceLang: "EN", BilledCharacters: 5, Customizations: &deepl.TextResultCustomizations{
			GlossaryIDs:                   []deepl.GlossaryID{},
			SkippedTranslationMemories:    []deepl.SkippedTranslationMemory{{TranslationMemoryID: "t", Reason: "not_found"}},
			TranslationMemorySearchCapped: true,
		}},
		"Language":        deepl.Language{Code: "DE", Name: "German", SupportsFormality: deepl.Ptr(true)},
		"LanguagePair":    deepl.LanguagePair{SourceLang: "en", TargetLang: "de"},
		"LanguageSupport": deepl.LanguageSupport{Code: "en", Name: "English", Status: "stable", UsableAsSource: true, Features: map[string]deepl.LanguageFeature{"formality": {Status: "beta"}}},
		"LanguageResource": deepl.LanguageResource{Name: "write", Features: map[string]deepl.ResourceFeature{
			"tone": {Name: "tone", NeedsTargetSupport: true},
		}},
		"GlossaryDictionaryEntries": deepl.GlossaryDictionaryEntries{SourceLang: "en", TargetLang: "de", Entries: deepl.GlossaryEntries{"a": "b"}},
		"SpokenTermsEntries":        deepl.SpokenTermsEntries{Lang: "en", Entries: []string{"x", "y"}},
		"TranslationMemoryExport":   deepl.TranslationMemoryExport{JobID: "j", TranslationMemoryID: "t", ReusedExisting: true},
		"TranslationMemoryJob": deepl.TranslationMemoryJob{
			ID: "j", Operation: "import", Product: "translation_memory", CreationTime: ts, UpdatedTime: ts,
			TranslationMemoryID: "t", DisplayName: "Legal", SourceContentType: "application/xml", SourceContentLength: 1024,
			Status: "failed", RequiredAction: "upload", DownloadURL: "https://x/dl", ExpiresAt: ts, ErrorMessage: "bad", SkippedSegmentCount: 2,
		},
		"DocumentStatus": deepl.DocumentStatus{ID: "d", Status: deepl.DocumentStatusCodeTranslating, BilledCharacters: 5, TimeRemaining: 7 * time.Second},
		"DeveloperKey": deepl.DeveloperKey{
			ID: "k", Label: "l", CreationTime: ts, DeactivatedTime: ts, IsDeactivated: true,
			UsageLimits: deepl.DeveloperKeyUsageLimits{Characters: deepl.Ptr(int64(5))},
		},
		"AdminUsageReport": deepl.AdminUsageReport{
			TotalUsage: usage, StartDate: d1, EndDate: d2, GroupBy: deepl.AdminUsageGroupByKeyAndDay,
			KeyUsages:       []deepl.KeyUsage{{APIKey: "abc", APIKeyLabel: "l", Usage: usage}},
			KeyAndDayUsages: []deepl.KeyUsage{{APIKey: "abc", Usage: usage, UsageDate: d1}},
		},
		"CustomTagUsageReport": deepl.CustomTagUsageReport{
			AggregateBy: deepl.UsageAggregateByDay, StartDate: d1, EndDate: d2, NextPage: deepl.Ptr(2),
			Usage: []deepl.CustomTagUsage{{CustomTag: "t", Breakdown: deepl.CustomTagUsageBreakdown{TotalCharacters: 3, SpeechToTextMinutes: 1.5}, UsageDate: d1}},
		},
		"LanguagePairUsageReport": deepl.LanguagePairUsageReport{
			GroupBy: []deepl.LanguagePairUsageGroupBy{deepl.LanguagePairUsageGroupByKey}, AggregateBy: deepl.UsageAggregateByPeriod,
			StartDate: d1, EndDate: d2,
			LanguagePairUsages: []deepl.LanguagePairUsage{{SourceLang: "EN", TargetLang: "DE", APIKey: "abc", UsageDate: d1, Usage: usage}},
		},
	}
	for name, v := range cases {
		t.Run(name, func(t *testing.T) {
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			got := reflect.New(reflect.TypeOf(v))
			if err := json.Unmarshal(b, got.Interface()); err != nil {
				t.Fatalf("%s: %v", b, err)
			}
			if !reflect.DeepEqual(got.Elem().Interface(), v) {
				t.Errorf("round trip changed the value:\n got  %+v\n want %+v\n json %s", got.Elem().Interface(), v, b)
			}
		})
	}
}
