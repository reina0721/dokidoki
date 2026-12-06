package contributions

import (
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
)

// marshalExportBundle serializes ExportBundle as camelCase JSON without introducing
// wire json tags on non-HTTP structs.
func marshalExportBundle(bundle api.ExportBundle) ([]byte, error) {
	history := make([]map[string]any, 0, len(bundle.SearchHistory))
	for _, entry := range bundle.SearchHistory {
		history = append(history, map[string]any{
			"termId":          entry.TermID,
			"query":           entry.Query,
			"normalizedQuery": entry.NormalizedQuery,
			"searchCount":     entry.SearchCount,
			"createdAt":       entry.CreatedAt,
			"updatedAt":       entry.UpdatedAt,
		})
	}
	return json.MarshalIndent(map[string]any{
		"searchHistory": history,
	}, "", "  ")
}
