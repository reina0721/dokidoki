package mmdb

import (
	"context"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"sync"

	"github.com/oschwald/maxminddb-golang/v2"

	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

type cityRecord struct {
	Country struct {
		ISOCode string            `maxminddb:"iso_code"`
		Names   map[string]string `maxminddb:"names"`
	} `maxminddb:"country"`
	RegisteredCountry struct {
		ISOCode string            `maxminddb:"iso_code"`
		Names   map[string]string `maxminddb:"names"`
	} `maxminddb:"registered_country"`
	Subdivisions []struct {
		ISOCode string            `maxminddb:"iso_code"`
		Names   map[string]string `maxminddb:"names"`
	} `maxminddb:"subdivisions"`
	City struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"city"`
}

// Reader implements geoip.Lookup over an offline MMDB file opened during host Init
// and optionally hot-reloaded via runtimecfg.
type Reader struct {
	path     string
	reader   runtimecfg.Reader
	snap     runtimecfg.Snapshot[Settings]
	liveSnap bool

	mu         sync.RWMutex
	db         *maxminddb.Reader
	openedPath string
	closed     bool
	unsub      func()
}

func New(path string) *Reader {
	return &Reader{path: strings.TrimSpace(path)}
}

// WithRuntimeCfg binds optional dynamic Console configuration for mmdb_path without performing I/O.
func (r *Reader) WithRuntimeCfg(reader runtimecfg.Reader) *Reader {
	r.reader = reader
	if reader == nil {
		return r
	}
	_, r.liveSnap = reader.(runtimecfg.SnapshotProvider)
	r.snap = runtimecfg.NewSnapshot(reader, Namespace, Settings{MMDBPath: r.path})
	return r
}

func (r *Reader) effectivePath(ctx context.Context) string {
	if r.snap != nil && r.liveSnap {
		return normalizePath(r.snap.Get().MMDBPath)
	}
	if r.reader != nil {
		if loaded, _, err := runtimecfg.Load(ctx, r.reader, Namespace, Settings{MMDBPath: r.path}); err == nil {
			return normalizePath(loaded.MMDBPath)
		}
	}
	return normalizePath(r.path)
}

// Open memory-maps or opens the configured MMDB file. An empty path stays a graceful no-op.
func (r *Reader) Open(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	desired := r.effectivePath(ctx)

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	if r.snap != nil && r.liveSnap && r.unsub == nil {
		r.unsub = r.snap.Watch(func(_, next Settings) {
			r.reloadBestEffort(normalizePath(next.MMDBPath))
		})
	}
	if desired == "" {
		return nil
	}
	if r.db != nil && r.openedPath == desired {
		return nil
	}
	db, err := maxminddb.Open(desired)
	if err != nil {
		return fmt.Errorf("open geoip database: %w", err)
	}
	old := r.db
	r.db = db
	r.openedPath = desired
	if old != nil {
		// Superseded MMDB handle is no longer reachable after atomic swap under lock.
		_ = old.Close()
	}
	return nil
}

func (r *Reader) reloadBestEffort(nextPath string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || nextPath == r.openedPath {
		return
	}
	if nextPath == "" {
		old := r.db
		r.db = nil
		r.openedPath = ""
		if old != nil {
			// GeoIP path was cleared dynamically; closing the previous mmap releases descriptors safely.
			_ = old.Close()
		}
		return
	}
	db, err := maxminddb.Open(nextPath)
	if err != nil {
		return
	}
	old := r.db
	r.db = db
	r.openedPath = nextPath
	if old != nil {
		// Superseded MMDB handle is no longer referenced after installing the reloaded reader.
		_ = old.Close()
	}
}

func (r *Reader) ensureDynamicLoaded(desired string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || desired == r.openedPath {
		return nil
	}
	if desired == "" {
		old := r.db
		r.db = nil
		r.openedPath = ""
		if old != nil {
			// GeoIP path was cleared dynamically; closing the previous mmap releases descriptors safely.
			_ = old.Close()
		}
		return nil
	}
	db, err := maxminddb.Open(desired)
	if err != nil {
		return fmt.Errorf("open geoip database: %w", err)
	}
	old := r.db
	r.db = db
	r.openedPath = desired
	if old != nil {
		// Superseded MMDB handle is no longer referenced after installing the reloaded reader.
		_ = old.Close()
	}
	return nil
}

// Close releases the underlying MMDB reader during host shutdown.
func (r *Reader) Close() error {
	r.mu.Lock()
	r.closed = true
	unsub := r.unsub
	r.unsub = nil
	db := r.db
	r.db = nil
	r.openedPath = ""
	r.mu.Unlock()

	if unsub != nil {
		unsub()
	}
	if db == nil {
		return nil
	}
	return db.Close()
}

func (r *Reader) LookupIP(ctx context.Context, addr netip.Addr, locales []string) (geoip.Location, bool, error) {
	if err := ctx.Err(); err != nil {
		return geoip.Location{}, false, err
	}
	if !addr.IsValid() {
		return geoip.Location{}, false, nil
	}
	addr = addr.Unmap()

	if r.reader != nil {
		desired := r.effectivePath(ctx)
		r.mu.RLock()
		needsSync := !r.closed && desired != r.openedPath
		r.mu.RUnlock()
		if needsSync {
			if err := r.ensureDynamicLoaded(desired); err != nil {
				// If a previous valid database is still loaded, preserve continuity on bad reload path.
				r.mu.RLock()
				hasFallback := r.db != nil
				r.mu.RUnlock()
				if !hasFallback {
					return geoip.Location{}, false, err
				}
			}
		}
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.db == nil {
		return geoip.Location{}, false, nil
	}

	res := r.db.Lookup(addr)
	if err := res.Err(); err != nil {
		return geoip.Location{}, false, err
	}
	if !res.Found() {
		return geoip.Location{}, false, nil
	}

	var rec cityRecord
	if err := res.Decode(&rec); err != nil {
		return geoip.Location{}, false, err
	}
	loc := recordToLocation(rec, locales)
	if loc == (geoip.Location{}) {
		return geoip.Location{}, false, nil
	}
	return loc, true, nil
}

func recordToLocation(rec cityRecord, locales []string) geoip.Location {
	countryCode := rec.Country.ISOCode
	countryNames := rec.Country.Names
	if countryCode == "" && len(countryNames) == 0 {
		countryCode = rec.RegisteredCountry.ISOCode
		countryNames = rec.RegisteredCountry.Names
	}

	loc := geoip.Location{
		CountryCode: countryCode,
		CountryName: SelectLocalizedName(countryNames, locales),
		CityName:    SelectLocalizedName(rec.City.Names, locales),
	}
	if len(rec.Subdivisions) > 0 {
		loc.RegionCode = rec.Subdivisions[0].ISOCode
		loc.RegionName = SelectLocalizedName(rec.Subdivisions[0].Names, locales)
	}
	return loc
}

// SelectLocalizedName picks the best display string from an MMDB names map using BCP-47 preference fallback.
func SelectLocalizedName(names map[string]string, locales []string) string {
	if len(names) == 0 {
		return ""
	}
	lowerLookup := make(map[string]string, len(names))
	for k, v := range names {
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			continue
		}
		norm := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(k), "_", "-"))
		lowerLookup[norm] = trimmed
	}
	if len(lowerLookup) == 0 {
		return ""
	}

	try := func(candidates ...string) (string, bool) {
		for _, c := range candidates {
			if val, ok := lowerLookup[c]; ok {
				return val, true
			}
		}
		return "", false
	}

	for _, raw := range locales {
		tag := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(raw), "_", "-"))
		if tag == "" {
			continue
		}
		if val, ok := try(tag); ok {
			return val
		}

		// Handle Chinese script and regional tags used across GeoLite2/DB-IP databases.
		switch {
		case tag == "zh-hans" || strings.HasPrefix(tag, "zh-hans-") || tag == "zh-cn" || tag == "zh-sg":
			if val, ok := try("zh-cn", "zh-hans", "zh"); ok {
				return val
			}
		case tag == "zh-hant" || strings.HasPrefix(tag, "zh-hant-") || tag == "zh-tw" || tag == "zh-hk" || tag == "zh-mo":
			if val, ok := try("zh-tw", "zh-hant", "zh-cn", "zh"); ok {
				return val
			}
		case tag == "zh":
			if val, ok := try("zh-cn", "zh-hans", "zh"); ok {
				return val
			}
		}

		// Fall back from language-region / language-script-region to primary language subtag.
		if primary, _, hasDash := strings.Cut(tag, "-"); hasDash && primary != "" {
			if val, ok := try(primary); ok {
				return val
			}
		}
	}

	if val, ok := try("en"); ok {
		return val
	}
	for _, key := range slices.Sorted(maps.Keys(lowerLookup)) {
		return lowerLookup[key]
	}
	return ""
}
