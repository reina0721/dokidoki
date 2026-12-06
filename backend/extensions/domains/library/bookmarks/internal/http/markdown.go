package httpapi

import (
	"fmt"
	"math"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/api"
)

type workGroupKey struct {
	targetType string
	targetID   string
}

type workGroup struct {
	key   workGroupKey
	title string
	items []api.Bookmark
}

func formatTimestamp(seconds float64) string {
	if seconds < 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		seconds = 0
	}
	total := int64(math.Floor(seconds))
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func writeBlockquote(b *strings.Builder, quote string) {
	lines := strings.Split(strings.ReplaceAll(quote, "\r\n", "\n"), "\n")
	for _, line := range lines {
		b.WriteString("> ")
		b.WriteString(line)
		b.WriteByte('\n')
	}
}

// RenderExportMarkdown renders bookmarks grouped by work as clean structured UTF-8 Markdown.
func RenderExportMarkdown(items []api.Bookmark, tagFilter, targetTypeFilter string) string {
	var b strings.Builder
	b.WriteString("# Bookmarks & Notes Export\n\n")
	if tagFilter != "" || targetTypeFilter != "" {
		var parts []string
		if targetTypeFilter != "" {
			parts = append(parts, "Type: `"+targetTypeFilter+"`")
		}
		if tagFilter != "" {
			parts = append(parts, "Tag: `#"+tagFilter+"`")
		}
		b.WriteString("_Filters: ")
		b.WriteString(strings.Join(parts, " | "))
		b.WriteString("_\n\n")
	}
	if len(items) == 0 {
		b.WriteString("_No bookmarks matched the selected criteria._\n")
		return b.String()
	}

	groupIndex := make(map[workGroupKey]int)
	var groups []*workGroup
	for _, item := range items {
		k := workGroupKey{targetType: item.TargetType, targetID: item.TargetID}
		idx, ok := groupIndex[k]
		if !ok {
			idx = len(groups)
			groupIndex[k] = idx
			groups = append(groups, &workGroup{
				key:   k,
				title: item.WorkTitle,
			})
		}
		g := groups[idx]
		if g.title == "" && item.WorkTitle != "" {
			g.title = item.WorkTitle
		}
		g.items = append(g.items, item)
	}

	for gi, g := range groups {
		if gi > 0 {
			b.WriteByte('\n')
		}
		heading := g.title
		if heading == "" {
			heading = fmt.Sprintf("%s: %s", g.key.targetType, g.key.targetID)
		}
		b.WriteString("## ")
		b.WriteString(heading)
		b.WriteByte('\n')
		b.WriteString(fmt.Sprintf("- Type: `%s` | ID: `%s`\n\n", g.key.targetType, g.key.targetID))

		for _, item := range g.items {
			var headerParts []string
			if item.TimeSeconds != nil {
				ts := "[" + formatTimestamp(*item.TimeSeconds) + "]"
				if item.PartID != "" {
					ts += " (Part " + item.PartID + ")"
				}
				headerParts = append(headerParts, ts)
			}
			if item.ParagraphHash != "" {
				headerParts = append(headerParts, "Paragraph `"+item.ParagraphHash+"`")
			}
			if item.Color != "" {
				headerParts = append(headerParts, "Color: `"+item.Color+"`")
			}
			if created := formatMillis(item.CreatedAt); created != "" {
				headerParts = append(headerParts, created)
			}
			if len(headerParts) > 0 {
				b.WriteString("### ")
				b.WriteString(strings.Join(headerParts, " · "))
				b.WriteString("\n\n")
			}
			if item.QuoteText != "" {
				writeBlockquote(&b, item.QuoteText)
				b.WriteByte('\n')
			}
			if item.Note != "" {
				b.WriteString(item.Note)
				b.WriteString("\n\n")
			}
			if len(item.Tags) > 0 {
				var tags []string
				for _, t := range item.Tags {
					tags = append(tags, "#"+t)
				}
				b.WriteString("Tags: ")
				b.WriteString(strings.Join(tags, " "))
				b.WriteString("\n\n")
			}
		}
	}
	return b.String()
}
