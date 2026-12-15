package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

// SurfaceLock is the canonical, deterministic snapshot of external HTTP/OpenAPI,
// runtime configuration, dynamic runtimecfg.schemas, and datastore.schemas
// contracts across all leaves.
type SurfaceLock struct {
	Schema         int                 `json:"schema"`
	HTTPRoutes     []RouteSurface      `json:"httpRoutes"`
	OpenAPIFiles   []OpenAPIDigest     `json:"openAPIFiles"`
	ConfigUnits    []ConfigUnitSurface `json:"configUnits"`
	RuntimeSchemas []SetupSurface      `json:"runtimeSchemas,omitempty"`
	DBSetups       []SetupSurface      `json:"dbSetups"`
}

type RouteSurface struct {
	Route string `json:"route"`
	Leaf  string `json:"leaf"`
	Unit  string `json:"unit"`
}

type OpenAPIDigest struct {
	Leaf   string `json:"leaf"`
	SHA256 string `json:"sha256"`
}

type ConfigUnitSurface struct {
	Leaf string   `json:"leaf"`
	Unit string   `json:"unit"`
	Keys []string `json:"keys"`
}

type SetupSurface struct {
	Leaf string   `json:"leaf"`
	Unit string   `json:"unit"`
	IDs  []string `json:"ids"`
}

// ScanSurface inspects manifests and OpenAPI fragments under backendRoot.
func ScanSurface(backendRoot string) (SurfaceLock, error) {
	lock := SurfaceLock{Schema: 3}

	var manifestFiles []string
	for _, pattern := range []string{"extensions/*/*/extension.json", "extensions/domains/*/*/extension.json"} {
		matches, err := filepath.Glob(filepath.Join(backendRoot, filepath.FromSlash(pattern)))
		if err != nil {
			return SurfaceLock{}, err
		}
		manifestFiles = append(manifestFiles, matches...)
	}
	slices.Sort(manifestFiles)

	openAPISeen := map[string]bool{}
	for _, mf := range manifestFiles {
		var ext manifestfile.ExtensionFile
		if err := manifestfile.Read(mf, &ext); err != nil {
			return SurfaceLock{}, fmt.Errorf("read %s: %w", mf, err)
		}
		if ext.Build != "" {
			continue
		}
		leafDir, err := filepath.Rel(backendRoot, filepath.Dir(mf))
		if err != nil {
			return SurfaceLock{}, err
		}
		leafRel := filepath.ToSlash(leafDir)

		for _, u := range ext.Manifest.Units {
			if len(u.Config) > 0 {
				keys := slices.Clone(u.Config)
				slices.Sort(keys)
				lock.ConfigUnits = append(lock.ConfigUnits, ConfigUnitSurface{
					Leaf: leafRel,
					Unit: u.ID,
					Keys: slices.Compact(keys),
				})
			}
			var runtimeSchemaIDs []string
			var dbSetupIDs []string
			for _, c := range u.Contributes {
				switch c.Slot {
				case "transport.http.routes":
					for _, id := range c.IDs {
						lock.HTTPRoutes = append(lock.HTTPRoutes, RouteSurface{
							Route: strings.TrimSpace(id),
							Leaf:  leafRel,
							Unit:  u.ID,
						})
					}
					openAPISeen[leafRel] = true
				case "runtimecfg.schemas":
					for _, id := range c.IDs {
						if trimmed := strings.TrimSpace(id); trimmed != "" {
							runtimeSchemaIDs = append(runtimeSchemaIDs, trimmed)
						}
					}
				case "datastore.schemas":
					for _, id := range c.IDs {
						if trimmed := strings.TrimSpace(id); trimmed != "" {
							dbSetupIDs = append(dbSetupIDs, trimmed)
						}
					}
				}
			}
			if len(runtimeSchemaIDs) > 0 {
				slices.Sort(runtimeSchemaIDs)
				lock.RuntimeSchemas = append(lock.RuntimeSchemas, SetupSurface{
					Leaf: leafRel,
					Unit: u.ID,
					IDs:  slices.Compact(runtimeSchemaIDs),
				})
			}
			if len(dbSetupIDs) > 0 {
				slices.Sort(dbSetupIDs)
				lock.DBSetups = append(lock.DBSetups, SetupSurface{
					Leaf: leafRel,
					Unit: u.ID,
					IDs:  slices.Compact(dbSetupIDs),
				})
			}
		}

		if openAPISeen[leafRel] {
			oaPath := filepath.Join(filepath.Dir(mf), "openapi.yaml")
			if raw, readErr := os.ReadFile(oaPath); readErr == nil {
				norm := bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
				sum := sha256.Sum256(norm)
				lock.OpenAPIFiles = append(lock.OpenAPIFiles, OpenAPIDigest{
					Leaf:   leafRel,
					SHA256: hex.EncodeToString(sum[:]),
				})
			}
		}
	}

	_ = spi.Manifest{}
	sortSurface(&lock)
	return lock, nil
}

func sortSurface(lock *SurfaceLock) {
	slices.SortFunc(lock.HTTPRoutes, func(a, b RouteSurface) int {
		if c := strings.Compare(a.Route, b.Route); c != 0 {
			return c
		}
		if c := strings.Compare(a.Leaf, b.Leaf); c != 0 {
			return c
		}
		return strings.Compare(a.Unit, b.Unit)
	})
	slices.SortFunc(lock.OpenAPIFiles, func(a, b OpenAPIDigest) int {
		return strings.Compare(a.Leaf, b.Leaf)
	})
	slices.SortFunc(lock.ConfigUnits, func(a, b ConfigUnitSurface) int {
		if c := strings.Compare(a.Leaf, b.Leaf); c != 0 {
			return c
		}
		return strings.Compare(a.Unit, b.Unit)
	})
	slices.SortFunc(lock.RuntimeSchemas, func(a, b SetupSurface) int {
		if c := strings.Compare(a.Leaf, b.Leaf); c != 0 {
			return c
		}
		return strings.Compare(a.Unit, b.Unit)
	})
	slices.SortFunc(lock.DBSetups, func(a, b SetupSurface) int {
		if c := strings.Compare(a.Leaf, b.Leaf); c != 0 {
			return c
		}
		return strings.Compare(a.Unit, b.Unit)
	})
}
