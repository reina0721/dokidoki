package selection

import (
	"fmt"
	"path/filepath"
)

// OperationProfile identifies the packaged, single-purpose data-maintenance
// selection. Public HTTP and the default administrative tools keep their profiles.
func OperationProfile(root, edition, operation string) (string, error) {
	if (edition != "mongo" && edition != "sqlite") || operation != "verify-upload" {
		return "", fmt.Errorf("unknown operation %q for edition %q", operation, edition)
	}
	return filepath.Join(root, "extensions", "catalog", "datamaintain", operation+"."+edition+".profile.json"), nil
}
