package reports

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
)

func sampleReportFixtures() (api.AnalyticsOverview, api.AudienceDemographics) {
	ov := api.AnalyticsOverview{
		Range:     api.Range7d,
		Days:      2,
		StartDate: "2026-12-06",
		EndDate:   "2026-12-07",
		Series: []api.DailyMetric{
			{
				Date:           "2026-12-06",
				NewFollowers:   15,
				Unfollowers:    3,
				NetFollowers:   12,
				Impressions:    1200,
				Views:          400,
				Reads:          50,
				Likes:          60,
				Coins:          10,
				Favorites:      15,
				Reposts:        5,
				Comments:       12,
				EngagementRate: 0.2267,
			},
			{
				Date:           "2026-12-07",
				NewFollowers:   25,
				Unfollowers:    2,
				NetFollowers:   23,
				Impressions:    1800,
				Views:          600,
				Reads:          100,
				Likes:          90,
				Coins:          20,
				Favorites:      30,
				Reposts:        10,
				Comments:       18,
				EngagementRate: 0.24,
			},
		},
		Totals: api.MetricTotals{
			NewFollowers:   40,
			Unfollowers:    5,
			NetFollowers:   35,
			Impressions:    3000,
			Views:          1000,
			Reads:          150,
			Likes:          150,
			Coins:          30,
			Favorites:      45,
			Reposts:        15,
			Comments:       30,
			EngagementRate: 0.2348,
		},
		PreviousTotals: api.MetricTotals{
			NetFollowers: 20,
			Impressions:  2000,
			Views:        800,
		},
		DeltaPercent: api.MetricDelta{
			NetFollowers: 75,
			Impressions:  50,
			Views:        25,
		},
	}
	aud := api.AudienceDemographics{
		Range:     api.Range7d,
		Days:      7,
		StartDate: "2026-12-01",
		EndDate:   "2026-12-07",
		Devices:   api.DeviceDistribution{Web: 50, IOS: 30, Android: 15, TV: 5},
		NewVsReturning: api.NewVsReturning{
			NewViewers:       65,
			ReturningViewers: 35,
			NewRatio:         0.65,
			ReturningRatio:   0.35,
		},
		InterestTags: []api.InterestTagBucket{
			{Tag: "animation", Count: 60, Ratio: 0.6},
			{Tag: "indie-music", Count: 40, Ratio: 0.4},
		},
	}
	return ov, aud
}

func TestGenerateCSVValidRFC4180(t *testing.T) {
	ov, aud := sampleReportFixtures()
	raw, err := GenerateCSV("creator-uuid-1", ov, aud)
	if err != nil {
		t.Fatalf("GenerateCSV: %v", err)
	}
	if !bytes.Contains(raw, []byte("\r\n")) {
		t.Fatal("expected CRLF RFC 4180 line endings")
	}
	r := csv.NewReader(bytes.NewReader(raw))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatalf("csv.ReadAll: %v", err)
	}
	if len(rows) < 6 {
		t.Fatalf("expected header + daily + totals + delta + audience rows, got %d", len(rows))
	}
	if rows[0][0] != "date" || rows[0][12] != "engagementRate" {
		t.Fatalf("unexpected CSV header: %v", rows[0])
	}
	if rows[3][0] != "TOTAL" || rows[3][5] != "1000" {
		t.Fatalf("unexpected TOTAL row: %v", rows[3])
	}
	if rows[4][0] != "DELTA_PERCENT" || rows[4][5] != "25.00" {
		t.Fatalf("unexpected DELTA_PERCENT row: %v", rows[4])
	}
	if !strings.Contains(string(raw), "interestTag,animation,60") {
		t.Fatalf("expected interest tag row in CSV output")
	}
}

func TestGeneratePDFHeaderAndStructure(t *testing.T) {
	ov, aud := sampleReportFixtures()
	raw, err := GeneratePDF("creator-uuid-1", ov, aud, time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GeneratePDF: %v", err)
	}
	if !bytes.HasPrefix(raw, []byte("%PDF-")) {
		t.Fatalf("expected valid %%PDF- header, got %q", string(raw[:min(16, len(raw))]))
	}
	if !bytes.Contains(raw, []byte("%%EOF")) {
		t.Fatal("expected valid PDF EOF trailer")
	}
	if len(raw) < 1000 {
		t.Fatalf("expected non-trivial multi-section PDF document, got %d bytes", len(raw))
	}
}
