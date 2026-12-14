package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
)

type feedOptions struct {
	Dir                string
	Version            string
	Channel            string
	Component          string
	ArchiveFormat      string
	BaseURL            string
	RolloutPercentage  int
	SplitManifests     bool
	MinUpgradeFrom     string
	MinRollbackVersion string
	ExtraResources     []string
	SigningKeyEnv      string
	ExpiresIn          time.Duration
	Now                time.Time
}

func generateSigningKeyPair() error {
	pub, priv, err := release.GenerateSigningKey()
	if err != nil {
		return err
	}
	seed := base64.StdEncoding.EncodeToString(priv.Seed())
	out := struct {
		KeyID            string `json:"keyId"`
		TrustedPublicKey string `json:"trustedPublicKey"`
		SigningSeed      string `json:"signingSeed"`
	}{
		KeyID:            pub.ID,
		TrustedPublicKey: release.FormatPublicKey(pub.Key),
		SigningSeed:      seed,
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func loadSigningKeys(raw string) ([]ed25519.PrivateKey, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("signing key is required when publishing an update feed")
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' || r == ' ' })
	keys := make([]ed25519.PrivateKey, 0, len(parts))
	for _, p := range parts {
		k, err := release.ParsePrivateKey(p)
		if err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	return keys, nil
}

func publicKeysFromPrivate(keys []ed25519.PrivateKey) []release.PublicKey {
	out := make([]release.PublicKey, 0, len(keys))
	for _, k := range keys {
		pub := k.Public().(ed25519.PublicKey)
		out = append(out, release.PublicKey{
			ID:  release.KeyID(pub),
			Key: pub,
		})
	}
	return out
}

func commandRole(cmd string) string {
	switch cmd {
	case "server", "video-index-worker", "media-worker", "realtime-gateway", "async-worker":
		return "daemon"
	case "system-updater":
		return "supervisor"
	default:
		return "oneshot"
	}
}

func normalizedInstalledFilename(cmd string, tg target) string {
	name := cmd
	if cmd == "server" {
		name = "dokidoki"
	}
	return name + tg.suffix()
}

func publishFeed(distDir string, ts []target, opts feedOptions, keys []ed25519.PrivateKey) error {
	sv, err := release.ParseSemVer(opts.Version)
	if err != nil {
		return fmt.Errorf("invalid release version: %w", err)
	}
	canonVer := sv.CoreString()
	if !release.ValidChannelName(opts.Channel) {
		return errors.New("invalid channel name")
	}
	comp := strings.TrimSpace(opts.Component)
	if comp == "" {
		comp = "dokidoki-server"
	}
	if !release.ValidComponentIdentifier(comp) {
		return errors.New("invalid component identifier")
	}
	archFmt := strings.TrimSpace(opts.ArchiveFormat)
	if archFmt == "" {
		archFmt = "tar.zst"
	}
	switch archFmt {
	case "tar.zst", "tar.gz", "zip":
	default:
		return fmt.Errorf("unsupported archive format %q", archFmt)
	}

	now := opts.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC().Truncate(time.Second)
	}
	expiresIn := opts.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 180 * 24 * time.Hour
	}
	expTime := now.Add(expiresIn)

	artifactsDir := filepath.Join(opts.Dir, "artifacts", "v"+canonVer)
	if err := os.MkdirAll(artifactsDir, 0755); err != nil {
		return err
	}

	resources := make([]release.ResourceSpec, 0, len(ts)+len(opts.ExtraResources))
	var revision string

	for _, tg := range ts {
		localManifest, err := readManifestFrom(distDir, tg)
		if err != nil {
			return err
		}
		if revision == "" {
			revision = localManifest.Source.Revision
		}
		archiveName := comp + "-" + tg.name() + "." + archFmt
		archivePath := filepath.Join(artifactsDir, archiveName)
		if err := packServerArchive(distDir, localManifest.Binaries, archivePath, archFmt); err != nil {
			return err
		}
		archiveHash, err := digest(archivePath)
		if err != nil {
			return err
		}
		archiveStat, err := os.Stat(archivePath)
		if err != nil {
			return err
		}

		specs := make([]release.BinarySpec, 0, len(localManifest.Binaries))
		primaryProfile := "serverfull"
		for _, bin := range localManifest.Binaries {
			if bin.Command == "server" && bin.Profile != "" {
				primaryProfile = bin.Profile
			}
			specs = append(specs, release.BinarySpec{
				Command:   bin.Command,
				Profile:   bin.Profile,
				File:      normalizedInstalledFilename(bin.Command, tg),
				Entry:     bin.File,
				Role:      commandRole(bin.Command),
				SHA256:    bin.SHA256,
				Bytes:     bin.Bytes,
				GoVersion: bin.GoVersion,
			})
		}

		relURL := "artifacts/v" + canonVer + "/" + archiveName
		if opts.BaseURL != "" {
			relURL = "v" + canonVer + "/" + archiveName
		}

		res := release.ResourceSpec{
			ID:        comp + "-" + tg.name(),
			Component: comp,
			Kind:      "executable",
			Match: release.ResourceSelector{
				Profile: primaryProfile,
				OS:      tg.OS,
				Arch:    tg.Arch,
			},
			URL:    relURL,
			Size:   archiveStat.Size(),
			Digest: "sha256:" + archiveHash,
			Format: archFmt,
			Extract: release.ExtractSpec{
				Mode:     "multi_binary",
				Binaries: specs,
			},
		}
		if err := release.ValidateResourceSpec(res); err != nil {
			return err
		}
		resources = append(resources, res)
	}

	for _, rawExtra := range opts.ExtraResources {
		extraRes, err := parseExtraResourceFlag(rawExtra, artifactsDir, canonVer, opts.BaseURL != "")
		if err != nil {
			return err
		}
		resources = append(resources, extraRes)
	}

	var rollout *release.RolloutPolicy
	if opts.RolloutPercentage > 0 && opts.RolloutPercentage < 100 {
		rollout = &release.RolloutPolicy{
			Percentage:        opts.RolloutPercentage,
			Seed:              canonVer,
			AllowManualBypass: true,
		}
	} else if opts.RolloutPercentage == 0 {
		rollout = &release.RolloutPolicy{
			Percentage:        0,
			Seed:              canonVer,
			AllowManualBypass: true,
		}
	}

	relEntry := release.ReleaseEntry{
		Version:        canonVer,
		PublishedAt:    now,
		SourceRevision: revision,
		Policy: release.ReleasePolicy{
			Urgency: "routine",
			Rollout: rollout,
			Constraints: release.TransitionConstraints{
				MinUpgradeFrom:     opts.MinUpgradeFrom,
				MinRollbackVersion: opts.MinRollbackVersion,
			},
		},
		Resources: resources,
	}

	indexPath := filepath.Join(opts.Dir, "index.json")
	var idx release.UpdateIndex
	var existingReleases []release.ReleaseEntry
	if existingRaw, err := os.ReadFile(indexPath); err == nil {
		if err := json.Unmarshal(existingRaw, &idx); err != nil {
			return fmt.Errorf("existing index.json: %w", err)
		}
		if existingCh, ok := idx.Channels[opts.Channel]; ok {
			if len(existingCh.Releases) > 0 {
				existingReleases = existingCh.Releases
			} else if existingCh.ManifestURL != "" {
				cmPath := filepath.Join(opts.Dir, filepath.FromSlash(existingCh.ManifestURL))
				if cmRaw, cmErr := os.ReadFile(cmPath); cmErr == nil {
					var cm release.ChannelManifest
					if json.Unmarshal(cmRaw, &cm) == nil {
						existingReleases = cm.Releases
					}
				}
			}
		}
	}

	if idx.Channels == nil {
		idx.Channels = make(map[string]release.ChannelEntry)
	}
	idx.SchemaVersion = release.FeedSchemaVersion
	idx.Product = release.ProductName
	idx.Sequence++
	idx.GeneratedAt = now
	idx.ExpiresAt = &expTime
	if opts.BaseURL != "" {
		idx.BaseURL = opts.BaseURL
	}

	merged := mergeAndSortReleases(existingReleases, relEntry, sv)
	latestVer := merged[0].Version

	if opts.SplitManifests {
		chDir := filepath.Join(opts.Dir, "channels")
		if err := os.MkdirAll(chDir, 0755); err != nil {
			return err
		}
		cm := release.ChannelManifest{
			SchemaVersion: release.FeedSchemaVersion,
			Channel:       opts.Channel,
			LatestVersion: latestVer,
			Releases:      merged,
		}
		if err := release.SignChannelManifest(keys, &cm); err != nil {
			return err
		}
		cmBytes, err := marshalIndentedJSON(cm)
		if err != nil {
			return err
		}
		cmRelPath := "channels/" + opts.Channel + ".json"
		if err := os.WriteFile(filepath.Join(opts.Dir, filepath.FromSlash(cmRelPath)), cmBytes, 0644); err != nil {
			return err
		}
		cmDigest, err := digest(filepath.Join(opts.Dir, filepath.FromSlash(cmRelPath)))
		if err != nil {
			return err
		}
		idx.Channels[opts.Channel] = release.ChannelEntry{
			LatestVersion: latestVer,
			ManifestURL:   cmRelPath,
			SHA256:        "sha256:" + cmDigest,
			Bytes:         int64(len(cmBytes)),
		}
	} else {
		idx.Channels[opts.Channel] = release.ChannelEntry{
			LatestVersion: latestVer,
			Releases:      merged,
		}
	}

	if err := release.SignUpdateIndex(keys, &idx); err != nil {
		return err
	}
	idxBytes, err := marshalIndentedJSON(idx)
	if err != nil {
		return err
	}

	// Self-verify the emitted UpdateIndex document before committing to disk.
	pubs := publicKeysFromPrivate(keys)
	parsedIdx, err := release.ParseAndValidateUpdateIndex(idxBytes, opts.Channel, now, idx.Sequence, true)
	if err != nil {
		return fmt.Errorf("self-validate index schema: %w", err)
	}
	if _, err := release.VerifyUpdateIndex(pubs, parsedIdx, idxBytes, nil); err != nil {
		return fmt.Errorf("self-verify index signature: %w", err)
	}
	if err := os.WriteFile(indexPath, idxBytes, 0644); err != nil {
		return err
	}
	detachedSig, err := release.SignPayloadSet(keys, idxBytes)
	if err != nil {
		return err
	}
	return os.WriteFile(indexPath+".sig", detachedSig, 0644)
}

func mergeAndSortReleases(existing []release.ReleaseEntry, next release.ReleaseEntry, nextSV release.SemVer) []release.ReleaseEntry {
	merged := slices.Clone(existing)
	replaced := false
	for i := range merged {
		curSV, err := release.ParseSemVer(merged[i].Version)
		if err == nil && release.CompareSemVer(curSV, nextSV) == 0 {
			merged[i] = next
			replaced = true
			break
		}
	}
	if !replaced {
		merged = append(merged, next)
	}
	slices.SortFunc(merged, func(a, b release.ReleaseEntry) int {
		av, _ := release.ParseSemVer(a.Version)
		bv, _ := release.ParseSemVer(b.Version)
		return -release.CompareSemVer(av, bv)
	})
	return merged
}

// parseExtraResourceFlag parses "<id>:<component>:<kind>:<format>:<fileOrUrl>[:<sha256>:<bytes>]".
func parseExtraResourceFlag(spec, artifactsDir, canonVer string, hasCustomBase bool) (release.ResourceSpec, error) {
	parts := strings.Split(spec, ":")
	if len(parts) < 5 {
		return release.ResourceSpec{}, fmt.Errorf("invalid -extra-resource %q", spec)
	}
	id, comp, kind, format := parts[0], parts[1], parts[2], parts[3]
	isRemote := len(parts) >= 6 && (parts[4] == "https" || parts[4] == "http")

	var targetRef, shaHex string
	var sizeBytes int64
	if isRemote {
		if len(parts) < 8 {
			return release.ResourceSpec{}, fmt.Errorf("remote URL in -extra-resource %q requires :<sha256>:<bytes>", spec)
		}
		sizeVal, err := strconv.ParseInt(parts[len(parts)-1], 10, 64)
		if err != nil {
			return release.ResourceSpec{}, err
		}
		shaHex = parts[len(parts)-2]
		targetRef = strings.Join(parts[4:len(parts)-2], ":")
		sizeBytes = sizeVal
	} else {
		localFile := parts[4]
		h, err := digest(localFile)
		if err != nil {
			return release.ResourceSpec{}, err
		}
		st, err := os.Stat(localFile)
		if err != nil {
			return release.ResourceSpec{}, err
		}
		baseName := filepath.Base(localFile)
		dstPath := filepath.Join(artifactsDir, baseName)
		if err := copyFile(localFile, dstPath); err != nil {
			return release.ResourceSpec{}, err
		}
		shaHex = h
		sizeBytes = st.Size()
		if hasCustomBase {
			targetRef = "v" + canonVer + "/" + baseName
		} else {
			targetRef = "artifacts/v" + canonVer + "/" + baseName
		}
	}

	extractMode := "directory"
	if format == "raw" {
		extractMode = "single_file"
	}
	res := release.ResourceSpec{
		ID:        id,
		Component: comp,
		Kind:      kind,
		Match:     release.ResourceSelector{OS: "*", Arch: "*"},
		URL:       targetRef,
		Size:      sizeBytes,
		Digest:    "sha256:" + shaHex,
		Format:    format,
		Extract:   release.ExtractSpec{Mode: extractMode},
	}
	if err := release.ValidateResourceSpec(res); err != nil {
		return release.ResourceSpec{}, err
	}
	return res, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() {
		// Closing source file after copy requires no extra recovery.
		_ = in.Close()
	}()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		// Close destination handle before returning write error.
		_ = out.Close()
		return err
	}
	return out.Close()
}

func packServerArchive(distDir string, binaries []artifact, dstPath, format string) error {
	switch format {
	case "tar.zst":
		return packTarZst(distDir, binaries, dstPath)
	case "tar.gz":
		return packTarGz(distDir, binaries, dstPath)
	case "zip":
		return packZip(distDir, binaries, dstPath)
	default:
		return fmt.Errorf("unsupported archive format %q", format)
	}
}

func packTarZst(distDir string, binaries []artifact, dstPath string) error {
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	zw, err := zstd.NewWriter(out, zstd.WithEncoderLevel(zstd.SpeedBetterCompression))
	if err != nil {
		// Close file handle when zstd encoder initialization fails.
		_ = out.Close()
		return err
	}
	tw := tar.NewWriter(zw)
	if err := writeTarBinaries(tw, distDir, binaries); err != nil {
		// Close tar writer on error path before closing underlying zstd writer.
		_ = tw.Close()
		// Close zstd writer on error path before closing file handle.
		_ = zw.Close()
		// Close file handle on error path.
		_ = out.Close()
		return err
	}
	if err := tw.Close(); err != nil {
		// Close zstd writer if tar trailer flush fails.
		_ = zw.Close()
		// Close file handle if tar trailer flush fails.
		_ = out.Close()
		return err
	}
	if err := zw.Close(); err != nil {
		// Close file handle if zstd frame flush fails.
		_ = out.Close()
		return err
	}
	return out.Close()
}

func packTarGz(distDir string, binaries []artifact, dstPath string) error {
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	gz, err := gzip.NewWriterLevel(out, gzip.BestCompression)
	if err != nil {
		// Close file handle when gzip initialization fails.
		_ = out.Close()
		return err
	}
	tw := tar.NewWriter(gz)
	if err := writeTarBinaries(tw, distDir, binaries); err != nil {
		// Close tar writer on error path.
		_ = tw.Close()
		// Close gzip writer on error path.
		_ = gz.Close()
		// Close file handle on error path.
		_ = out.Close()
		return err
	}
	if err := tw.Close(); err != nil {
		// Close gzip writer if tar trailer flush fails.
		_ = gz.Close()
		// Close file handle if tar trailer flush fails.
		_ = out.Close()
		return err
	}
	if err := gz.Close(); err != nil {
		// Close file handle if gzip trailer flush fails.
		_ = out.Close()
		return err
	}
	return out.Close()
}

func writeTarBinaries(tw *tar.Writer, distDir string, binaries []artifact) error {
	for _, b := range binaries {
		srcPath := filepath.Join(distDir, b.File)
		f, err := os.Open(srcPath)
		if err != nil {
			return err
		}
		st, err := f.Stat()
		if err != nil {
			// Close source binary if Stat fails.
			_ = f.Close()
			return err
		}
		hdr := &tar.Header{
			Name:    b.File,
			Mode:    0755,
			Size:    st.Size(),
			ModTime: time.Unix(0, 0).UTC(),
			Format:  tar.FormatPAX,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			// Close source binary if tar header write fails.
			_ = f.Close()
			return err
		}
		if _, err := io.Copy(tw, f); err != nil {
			// Close source binary if tar payload write fails.
			_ = f.Close()
			return err
		}
		// Close read-only source binary before proceeding to next entry.
		_ = f.Close()
	}
	return nil
}

func packZip(distDir string, binaries []artifact, dstPath string) error {
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(out)
	for _, b := range binaries {
		srcPath := filepath.Join(distDir, b.File)
		f, err := os.Open(srcPath)
		if err != nil {
			// Close zip writer on error path.
			_ = zw.Close()
			// Close file handle on error path.
			_ = out.Close()
			return err
		}
		hdr := &zip.FileHeader{
			Name:     b.File,
			Method:   zip.Deflate,
			Modified: time.Unix(0, 0).UTC(),
		}
		hdr.SetMode(0755)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			// Close source binary on zip header error.
			_ = f.Close()
			// Close zip writer on error path.
			_ = zw.Close()
			// Close file handle on error path.
			_ = out.Close()
			return err
		}
		if _, err := io.Copy(w, f); err != nil {
			// Close source binary on copy error.
			_ = f.Close()
			// Close zip writer on error path.
			_ = zw.Close()
			// Close file handle on error path.
			_ = out.Close()
			return err
		}
		// Close read-only source binary after zip entry copy completes.
		_ = f.Close()
	}
	if err := zw.Close(); err != nil {
		// Close file handle if zip central directory flush fails.
		_ = out.Close()
		return err
	}
	return out.Close()
}

func marshalIndentedJSON(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
