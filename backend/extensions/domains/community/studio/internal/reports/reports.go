// Package reports renders RFC 4180 CSV and multi-section PDF creator business
// analytics reports using encoding/csv and github.com/go-pdf/fpdf.
package reports

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
)

// GenerateCSV renders a standards-compliant RFC 4180 CSV report containing daily KPI
// series, period totals, period-over-period delta percentages, and anonymous audience summary.
func GenerateCSV(authorAccountID string, overview api.AnalyticsOverview, audience api.AudienceDemographics) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.UseCRLF = true

	header := []string{
		"date",
		"newFollowers",
		"unfollowers",
		"netFollowers",
		"impressions",
		"views",
		"reads",
		"likes",
		"coins",
		"favorites",
		"reposts",
		"comments",
		"engagementRate",
	}
	if err := w.Write(header); err != nil {
		return nil, err
	}
	for _, day := range overview.Series {
		row := []string{
			day.Date,
			strconv.FormatInt(day.NewFollowers, 10),
			strconv.FormatInt(day.Unfollowers, 10),
			strconv.FormatInt(day.NetFollowers, 10),
			strconv.FormatInt(day.Impressions, 10),
			strconv.FormatInt(day.Views, 10),
			strconv.FormatInt(day.Reads, 10),
			strconv.FormatInt(day.Likes, 10),
			strconv.FormatInt(day.Coins, 10),
			strconv.FormatInt(day.Favorites, 10),
			strconv.FormatInt(day.Reposts, 10),
			strconv.FormatInt(day.Comments, 10),
			strconv.FormatFloat(day.EngagementRate, 'f', 4, 64),
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	if err := w.Write([]string{
		"TOTAL",
		strconv.FormatInt(overview.Totals.NewFollowers, 10),
		strconv.FormatInt(overview.Totals.Unfollowers, 10),
		strconv.FormatInt(overview.Totals.NetFollowers, 10),
		strconv.FormatInt(overview.Totals.Impressions, 10),
		strconv.FormatInt(overview.Totals.Views, 10),
		strconv.FormatInt(overview.Totals.Reads, 10),
		strconv.FormatInt(overview.Totals.Likes, 10),
		strconv.FormatInt(overview.Totals.Coins, 10),
		strconv.FormatInt(overview.Totals.Favorites, 10),
		strconv.FormatInt(overview.Totals.Reposts, 10),
		strconv.FormatInt(overview.Totals.Comments, 10),
		strconv.FormatFloat(overview.Totals.EngagementRate, 'f', 4, 64),
	}); err != nil {
		return nil, err
	}
	if err := w.Write([]string{
		"DELTA_PERCENT",
		strconv.FormatFloat(overview.DeltaPercent.NewFollowers, 'f', 2, 64),
		strconv.FormatFloat(overview.DeltaPercent.Unfollowers, 'f', 2, 64),
		strconv.FormatFloat(overview.DeltaPercent.NetFollowers, 'f', 2, 64),
		strconv.FormatFloat(overview.DeltaPercent.Impressions, 'f', 2, 64),
		strconv.FormatFloat(overview.DeltaPercent.Views, 'f', 2, 64),
		strconv.FormatFloat(overview.DeltaPercent.Reads, 'f', 2, 64),
		strconv.FormatFloat(overview.DeltaPercent.Likes, 'f', 2, 64),
		strconv.FormatFloat(overview.DeltaPercent.Coins, 'f', 2, 64),
		strconv.FormatFloat(overview.DeltaPercent.Favorites, 'f', 2, 64),
		strconv.FormatFloat(overview.DeltaPercent.Reposts, 'f', 2, 64),
		strconv.FormatFloat(overview.DeltaPercent.Comments, 'f', 2, 64),
		strconv.FormatFloat(overview.DeltaPercent.EngagementRate, 'f', 2, 64),
	}); err != nil {
		return nil, err
	}

	// Append anonymous audience summary section.
	if err := w.Write([]string{}); err != nil {
		return nil, err
	}
	if err := w.Write([]string{"section", "metric", "value"}); err != nil {
		return nil, err
	}
	summaryRows := [][]string{
		{"meta", "authorAccountId", authorAccountID},
		{"meta", "range", overview.Range},
		{"meta", "period", overview.StartDate + ".." + overview.EndDate},
		{"audience", "devices.web", strconv.FormatInt(audience.Devices.Web, 10)},
		{"audience", "devices.ios", strconv.FormatInt(audience.Devices.IOS, 10)},
		{"audience", "devices.android", strconv.FormatInt(audience.Devices.Android, 10)},
		{"audience", "devices.tv", strconv.FormatInt(audience.Devices.TV, 10)},
		{"audience", "devices.other", strconv.FormatInt(audience.Devices.Other, 10)},
		{"audience", "newViewers", strconv.FormatInt(audience.NewVsReturning.NewViewers, 10)},
		{"audience", "returningViewers", strconv.FormatInt(audience.NewVsReturning.ReturningViewers, 10)},
	}
	for _, r := range summaryRows {
		if err := w.Write(r); err != nil {
			return nil, err
		}
	}
	for _, tag := range audience.InterestTags {
		if err := w.Write([]string{"interestTag", tag.Tag, strconv.FormatInt(tag.Count, 10)}); err != nil {
			return nil, err
		}
	}

	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// sanitizeASCII ensures PDF core Helvetica strings remain clean printable ASCII.
func sanitizeASCII(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= 32 && r <= 126 {
			b.WriteRune(r)
		} else {
			b.WriteByte('?')
		}
	}
	return b.String()
}

// GeneratePDF renders a multi-section creator analytics PDF report via github.com/go-pdf/fpdf.
func GeneratePDF(authorAccountID string, overview api.AnalyticsOverview, audience api.AudienceDemographics, generatedAt time.Time) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.SetAutoPageBreak(true, 15)
	pdf.AddPage()

	// Section 1: Report Header
	pdf.SetFont("Helvetica", "B", 16)
	pdf.CellFormat(0, 10, "DokiDoki Creator Studio Business Report", "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 10)
	pdf.CellFormat(0, 6, fmt.Sprintf("Creator: %s  |  Range: %s (%s to %s)",
		sanitizeASCII(authorAccountID),
		sanitizeASCII(overview.Range),
		sanitizeASCII(overview.StartDate),
		sanitizeASCII(overview.EndDate),
	), "", 1, "L", false, 0, "")
	pdf.CellFormat(0, 6, fmt.Sprintf("Generated At (UTC): %s", generatedAt.UTC().Format(time.RFC3339)), "", 1, "L", false, 0, "")
	pdf.Ln(4)

	// Section 2: Executive KPI Summary & Period-over-Period Delta
	pdf.SetFont("Helvetica", "B", 12)
	pdf.CellFormat(0, 8, "1. Executive KPI Summary", "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "B", 9)
	pdf.CellFormat(55, 7, "Metric", "1", 0, "L", false, 0, "")
	pdf.CellFormat(40, 7, "Current Period", "1", 0, "R", false, 0, "")
	pdf.CellFormat(40, 7, "Previous Period", "1", 0, "R", false, 0, "")
	pdf.CellFormat(40, 7, "Delta (%)", "1", 1, "R", false, 0, "")

	pdf.SetFont("Helvetica", "", 9)
	kpiRows := []struct {
		label string
		cur   string
		prev  string
		delta float64
	}{
		{"Net Followers", strconv.FormatInt(overview.Totals.NetFollowers, 10), strconv.FormatInt(overview.PreviousTotals.NetFollowers, 10), overview.DeltaPercent.NetFollowers},
		{"New Followers", strconv.FormatInt(overview.Totals.NewFollowers, 10), strconv.FormatInt(overview.PreviousTotals.NewFollowers, 10), overview.DeltaPercent.NewFollowers},
		{"Unfollowers", strconv.FormatInt(overview.Totals.Unfollowers, 10), strconv.FormatInt(overview.PreviousTotals.Unfollowers, 10), overview.DeltaPercent.Unfollowers},
		{"Impressions", strconv.FormatInt(overview.Totals.Impressions, 10), strconv.FormatInt(overview.PreviousTotals.Impressions, 10), overview.DeltaPercent.Impressions},
		{"Views", strconv.FormatInt(overview.Totals.Views, 10), strconv.FormatInt(overview.PreviousTotals.Views, 10), overview.DeltaPercent.Views},
		{"Reads", strconv.FormatInt(overview.Totals.Reads, 10), strconv.FormatInt(overview.PreviousTotals.Reads, 10), overview.DeltaPercent.Reads},
		{"Likes", strconv.FormatInt(overview.Totals.Likes, 10), strconv.FormatInt(overview.PreviousTotals.Likes, 10), overview.DeltaPercent.Likes},
		{"Coins", strconv.FormatInt(overview.Totals.Coins, 10), strconv.FormatInt(overview.PreviousTotals.Coins, 10), overview.DeltaPercent.Coins},
		{"Favorites", strconv.FormatInt(overview.Totals.Favorites, 10), strconv.FormatInt(overview.PreviousTotals.Favorites, 10), overview.DeltaPercent.Favorites},
		{"Reposts", strconv.FormatInt(overview.Totals.Reposts, 10), strconv.FormatInt(overview.PreviousTotals.Reposts, 10), overview.DeltaPercent.Reposts},
		{"Comments", strconv.FormatInt(overview.Totals.Comments, 10), strconv.FormatInt(overview.PreviousTotals.Comments, 10), overview.DeltaPercent.Comments},
		{"Engagement Rate", fmt.Sprintf("%.2f%%", overview.Totals.EngagementRate*100), fmt.Sprintf("%.2f%%", overview.PreviousTotals.EngagementRate*100), overview.DeltaPercent.EngagementRate},
	}
	for _, row := range kpiRows {
		pdf.CellFormat(55, 6, row.label, "1", 0, "L", false, 0, "")
		pdf.CellFormat(40, 6, row.cur, "1", 0, "R", false, 0, "")
		pdf.CellFormat(40, 6, row.prev, "1", 0, "R", false, 0, "")
		pdf.CellFormat(40, 6, fmt.Sprintf("%+.2f%%", row.delta), "1", 1, "R", false, 0, "")
	}
	pdf.Ln(5)

	// Section 3: Daily Performance Ledger
	pdf.SetFont("Helvetica", "B", 12)
	pdf.CellFormat(0, 8, "2. Daily Performance Ledger", "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "B", 8)
	pdf.CellFormat(24, 6, "Date", "1", 0, "L", false, 0, "")
	pdf.CellFormat(22, 6, "Net Fol.", "1", 0, "R", false, 0, "")
	pdf.CellFormat(26, 6, "Impressions", "1", 0, "R", false, 0, "")
	pdf.CellFormat(24, 6, "Views", "1", 0, "R", false, 0, "")
	pdf.CellFormat(20, 6, "Reads", "1", 0, "R", false, 0, "")
	pdf.CellFormat(20, 6, "Likes", "1", 0, "R", false, 0, "")
	pdf.CellFormat(20, 6, "Comments", "1", 0, "R", false, 0, "")
	pdf.CellFormat(24, 6, "Eng. Rate", "1", 1, "R", false, 0, "")

	pdf.SetFont("Helvetica", "", 8)
	for _, d := range overview.Series {
		pdf.CellFormat(24, 5.5, sanitizeASCII(d.Date), "1", 0, "L", false, 0, "")
		pdf.CellFormat(22, 5.5, strconv.FormatInt(d.NetFollowers, 10), "1", 0, "R", false, 0, "")
		pdf.CellFormat(26, 5.5, strconv.FormatInt(d.Impressions, 10), "1", 0, "R", false, 0, "")
		pdf.CellFormat(24, 5.5, strconv.FormatInt(d.Views, 10), "1", 0, "R", false, 0, "")
		pdf.CellFormat(20, 5.5, strconv.FormatInt(d.Reads, 10), "1", 0, "R", false, 0, "")
		pdf.CellFormat(20, 5.5, strconv.FormatInt(d.Likes, 10), "1", 0, "R", false, 0, "")
		pdf.CellFormat(20, 5.5, strconv.FormatInt(d.Comments, 10), "1", 0, "R", false, 0, "")
		pdf.CellFormat(24, 5.5, fmt.Sprintf("%.2f%%", d.EngagementRate*100), "1", 1, "R", false, 0, "")
	}
	pdf.Ln(5)

	// Section 4: Anonymous Audience Demographics
	pdf.SetFont("Helvetica", "B", 12)
	pdf.CellFormat(0, 8, "3. Anonymous Audience Demographics", "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 9)
	pdf.CellFormat(0, 6, fmt.Sprintf("Devices: Web=%d, iOS=%d, Android=%d, TV=%d, Other=%d",
		audience.Devices.Web, audience.Devices.IOS, audience.Devices.Android, audience.Devices.TV, audience.Devices.Other,
	), "", 1, "L", false, 0, "")
	pdf.CellFormat(0, 6, fmt.Sprintf("Viewer Mix: New=%d (%.1f%%), Returning=%d (%.1f%%)",
		audience.NewVsReturning.NewViewers, audience.NewVsReturning.NewRatio*100,
		audience.NewVsReturning.ReturningViewers, audience.NewVsReturning.ReturningRatio*100,
	), "", 1, "L", false, 0, "")
	if len(audience.InterestTags) > 0 {
		parts := make([]string, 0, len(audience.InterestTags))
		for i, t := range audience.InterestTags {
			if i >= 10 {
				break
			}
			parts = append(parts, fmt.Sprintf("%s (%d)", sanitizeASCII(t.Tag), t.Count))
		}
		pdf.MultiCell(0, 6, "Top Interest Tags: "+strings.Join(parts, ", "), "", "L", false)
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
