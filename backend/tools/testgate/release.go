package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	compatPackage   = "github.com/reina0721/dokidoki/backend/tests/compat"
	editionsPackage = "github.com/reina0721/dokidoki/backend/tests/editions"
	scenarios       = "TestCompleteReleaseScenarios"
	wire            = "TestSQLiteCompleteAnonymousWire"
)

func scenarioIDs(edition string) []testID {
	base := scenarios + "/" + edition
	var ids []testID
	for _, group := range []string{"A", "B", "C", "D", "D/capacity", "E", "F", "F/maintenance", "F/audit"} {
		ids = append(ids, testID{editionsPackage, base + "/" + group})
	}
	return ids
}

func wireIDs(root, edition string) ([]testID, error) {
	b, err := os.ReadFile(filepath.Join(root, "tests", "compat", "testdata", "wire", "anonymous.json"))
	if err != nil {
		return nil, err
	}
	var routes map[string]json.RawMessage
	if err = json.Unmarshal(b, &routes); err != nil {
		return nil, err
	}
	if len(routes) != 111 {
		return nil, fmt.Errorf("frozen wire contract has %d routes, want 111", len(routes))
	}
	owner, test := editionsPackage, wire
	if edition == "mongo" {
		owner, test = compatPackage, "TestFullHTTPAnonymousWire"
	}
	names := make([]string, 0, len(routes))
	for route := range routes {
		// testing.T.Run replaces the space between the method and path with an underscore.
		names = append(names, test+"/"+strings.ReplaceAll(route, " ", "_"))
	}
	slices.Sort(names)
	ids := make([]testID, 0, len(names))
	for _, name := range names {
		ids = append(ids, testID{owner, name})
	}
	return ids, nil
}

func verifyRelease(evidence, edition string) error {
	// stageProduct writes this report after checking each structured dependency
	// closure, building the executable, and inspecting its CGO_ENABLED setting.
	b, err := os.ReadFile(filepath.Join(evidence, edition+"-release.json"))
	if err != nil {
		return err
	}
	var reports map[string]struct {
		Profile       string `json:"profile"`
		ProfileDigest string `json:"profile_sha256"`
		BindingDigest string `json:"bindings_sha256"`
		BinaryDigest  string `json:"binary_sha256"`
		Packages      int    `json:"packages"`
	}
	if err = json.Unmarshal(b, &reports); err != nil {
		return err
	}
	hosts := map[string]string{"server": "serverfull", "data-maintenance": "datamaintain", "mail-delivery-ops": "maildeliveryops", "video-index-ops": "videoindexops", "video-index-worker": "videoindexworker"}
	if len(reports) != len(hosts) {
		return fmt.Errorf("%s release has %d host reports, want %d", edition, len(reports), len(hosts))
	}
	for cmd, profile := range hosts {
		report := reports[cmd]
		if report.Profile != profile || report.Packages < 1 {
			return fmt.Errorf("%s has incomplete %s release evidence", edition, cmd)
		}
		for _, sum := range []string{report.ProfileDigest, report.BindingDigest, report.BinaryDigest} {
			if digest, err := hex.DecodeString(sum); err != nil || len(digest) != 32 {
				return fmt.Errorf("%s release %s has an invalid SHA-256 digest", edition, cmd)
			}
		}
	}
	return nil
}
