package release

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"strings"
	"time"
)

const (
	FeedSchemaVersion      = 2
	GenerationRecordFormat = 2
	ProductName            = "dokidoki"
)

// TargetPlatform identifies an operating system and CPU architecture pair.
type TargetPlatform struct {
	OS   string `json:"os"`
	Arch string `json:"arch"`
}

func (t TargetPlatform) Name() string {
	return t.OS + "-" + t.Arch
}

// RuntimeCoordinates holds the structured runtime attributes used to match resources in UpdateIndex.
type RuntimeCoordinates struct {
	Component string            `json:"component"`
	Profile   string            `json:"profile,omitempty"`
	OS        string            `json:"os,omitempty"`
	Arch      string            `json:"arch,omitempty"`
	Labels    map[string]string `json:"labels,omitempty"`
}

// UpdateIndex is the Universal Update Source Schema v2 root document.
// It may be served at any root domain, arbitrary /xx/xx/xx route, or static JSON file path.
type UpdateIndex struct {
	SchemaVersion int                     `json:"schemaVersion"`
	Product       string                  `json:"product,omitempty"`
	Sequence      uint64                  `json:"sequence,omitempty"`
	GeneratedAt   time.Time               `json:"generatedAt"`
	ExpiresAt     *time.Time              `json:"expiresAt,omitempty"`
	BaseURL       string                  `json:"baseUrl,omitempty"`
	SignatureURL  string                  `json:"signatureUrl,omitempty"`
	Channels      map[string]ChannelEntry `json:"channels"`
	Signature     *SignatureSet           `json:"signature,omitempty"`
}

// ChannelEntry describes one release channel inside UpdateIndex, either inlining releases
// directly or delegating to an external ChannelManifest via ManifestURL.
type ChannelEntry struct {
	LatestVersion string         `json:"latestVersion"`
	ManifestURL   string         `json:"manifestUrl,omitempty"`
	SignatureURL  string         `json:"signatureUrl,omitempty"`
	SHA256        string         `json:"sha256,omitempty"`
	Bytes         int64          `json:"bytes,omitempty"`
	Releases      []ReleaseEntry `json:"releases,omitempty"`
}

// ChannelManifest is an optional delegated per-channel release catalog referenced via ChannelEntry.ManifestURL.
type ChannelManifest struct {
	SchemaVersion int            `json:"schemaVersion"`
	Channel       string         `json:"channel"`
	BaseURL       string         `json:"baseUrl,omitempty"`
	SignatureURL  string         `json:"signatureUrl,omitempty"`
	LatestVersion string         `json:"latestVersion"`
	Releases      []ReleaseEntry `json:"releases"`
	Signature     *SignatureSet  `json:"signature,omitempty"`
}

// RolloutPolicy controls stateless deterministic gray percentage rollouts.
type RolloutPolicy struct {
	Percentage        int    `json:"percentage"`
	Seed              string `json:"seed,omitempty"`
	AllowManualBypass bool   `json:"allowManualBypass"`
}

// RetractionPolicy marks a defective release as yanked/retracted and optionally points to a safe replacement.
type RetractionPolicy struct {
	Active          bool   `json:"active"`
	Reason          string `json:"reason,omitempty"`
	RedirectVersion string `json:"redirectVersion,omitempty"`
}

// TransitionConstraints defines version stepping-stone, rollback floor, and human approval requirements.
type TransitionConstraints struct {
	MinUpgradeFrom         string   `json:"minUpgradeFrom,omitempty"`
	SteppingStone          string   `json:"steppingStone,omitempty"`
	BlockedFromVersions    []string `json:"blockedFromVersions,omitempty"`
	MinRollbackVersion     string   `json:"minRollbackVersion,omitempty"`
	Breaking               bool     `json:"breaking,omitempty"`
	RequiresManualApproval bool     `json:"requiresManualApproval,omitempty"`
}

// OrchestrationPolicy defines multi-target barrier staging, batch ordering, and failure recovery rules.
type OrchestrationPolicy struct {
	AllStagedBeforeApply *bool      `json:"allStagedBeforeApply,omitempty"`
	ApplyOrder           [][]string `json:"applyOrder,omitempty"`
	FailureAction        string     `json:"failureAction,omitempty"`
}

func (o OrchestrationPolicy) RequireBarrierStaging() bool {
	if o.AllStagedBeforeApply == nil {
		return true
	}
	return *o.AllStagedBeforeApply
}

// ReleasePolicy groups rollout, retraction, version transition, and multi-service orchestration rules.
type ReleasePolicy struct {
	Urgency       string                `json:"urgency,omitempty"`
	Rollout       *RolloutPolicy        `json:"rollout,omitempty"`
	Retracted     *RetractionPolicy     `json:"retracted,omitempty"`
	Constraints   TransitionConstraints `json:"constraints,omitempty"`
	Orchestration OrchestrationPolicy   `json:"orchestration,omitempty"`
}

// ResourceSelector specifies structured matching criteria for a downloadable resource.
// An empty string or "*" acts as a wildcard matching any value on that dimension.
type ResourceSelector struct {
	Profile string            `json:"profile,omitempty"`
	OS      string            `json:"os,omitempty"`
	Arch    string            `json:"arch,omitempty"`
	Labels  map[string]string `json:"labels,omitempty"`
}

// BinarySpec describes a compiled executable inside a multi-binary archive or host generation.
type BinarySpec struct {
	Command   string `json:"command"`
	Profile   string `json:"profile,omitempty"`
	File      string `json:"file"`
	Entry     string `json:"entry,omitempty"`
	Role      string `json:"role,omitempty"`
	SHA256    string `json:"sha256"`
	Bytes     int64  `json:"bytes"`
	GoVersion string `json:"goVersion,omitempty"`
}

// ExtractSpec explicitly specifies how an archive or raw payload should be unpacked without guessing filenames.
type ExtractSpec struct {
	Mode            string       `json:"mode,omitempty"`
	Entry           string       `json:"entry,omitempty"`
	Binaries        []BinarySpec `json:"binaries,omitempty"`
	StripComponents int          `json:"stripComponents,omitempty"`
}

// ResourceSpec describes one field-matched downloadable resource within a ReleaseEntry.
type ResourceSpec struct {
	ID              string            `json:"id"`
	Component       string            `json:"component"`
	Kind            string            `json:"kind"`
	Version         string            `json:"version,omitempty"`
	Match           ResourceSelector  `json:"match,omitempty"`
	CompatiblePeers map[string]string `json:"compatiblePeers,omitempty"`
	URL             string            `json:"url,omitempty"`
	URLs            []string          `json:"urls,omitempty"`
	Size            int64             `json:"size"`
	Digest          string            `json:"digest"`
	Format          string            `json:"format"`
	Extract         ExtractSpec       `json:"extract,omitempty"`
}

// EffectiveVersion returns the resource-specific version if present, or falls back to releaseVersion.
func (r ResourceSpec) EffectiveVersion(releaseVersion string) string {
	if v := strings.TrimSpace(r.Version); v != "" {
		return strings.TrimPrefix(v, "v")
	}
	return strings.TrimPrefix(strings.TrimSpace(releaseVersion), "v")
}

// SHA256Hex returns the normalized 64-character lowercase SHA-256 hex digest.
func (r ResourceSpec) SHA256Hex() (string, bool) {
	return ParseSHA256Digest(r.Digest)
}

// ReleaseEntry represents a single published release version and its flat field-matched resource pool.
type ReleaseEntry struct {
	Version         string            `json:"version"`
	PublishedAt     time.Time         `json:"publishedAt"`
	SourceRevision  string            `json:"sourceRevision,omitempty"`
	MigrationNotice string            `json:"migrationNotice,omitempty"`
	Notes           map[string]string `json:"notes,omitempty"`
	NotesURL        string            `json:"notesUrl,omitempty"`
	Policy          ReleasePolicy     `json:"policy,omitempty"`
	Resources       []ResourceSpec    `json:"resources"`
}

// GenerationRecord is stored locally inside <UPDATE_ROOT_DIR>/releases/<ver>/generation.json
// alongside its signature so the minimal system-updater supervisor can independently verify staged binaries.
type GenerationRecord struct {
	Format             int            `json:"format"`
	Version            string         `json:"version"`
	Channel            string         `json:"channel,omitempty"`
	PublishedAt        time.Time      `json:"publishedAt"`
	MinUpgradeFrom     string         `json:"minUpgradeFrom,omitempty"`
	MinRollbackVersion string         `json:"minRollbackVersion,omitempty"`
	Target             TargetPlatform `json:"target"`
	SourceRevision     string         `json:"sourceRevision,omitempty"`
	Binaries           []BinarySpec   `json:"binaries"`
	Signature          *SignatureSet  `json:"signature,omitempty"`
}

// CanonicalGenerationPayload strips the inline signature and marshals GenerationRecord canonically.
func CanonicalGenerationPayload(rec GenerationRecord) ([]byte, error) {
	clean := rec
	clean.Signature = nil
	return json.Marshal(clean)
}

// ParseSHA256Digest accepts either "sha256:<64-lower-hex>" or "<64-lower-hex>".
func ParseSHA256Digest(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "sha256:")
	if !ValidSHA256Hex(s) {
		return "", false
	}
	return s, true
}

// ParseAndValidateUpdateIndex decodes and validates an UpdateIndex v2 document.
func ParseAndValidateUpdateIndex(raw []byte, expectedChannel string, now time.Time, minSequence uint64, requireExpiry bool) (UpdateIndex, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var idx UpdateIndex
	if err := dec.Decode(&idx); err != nil || dec.More() {
		return UpdateIndex{}, NewError(ErrInvalidContract, "malformed update index JSON")
	}
	if err := ValidateUpdateIndex(idx, expectedChannel, now, minSequence, requireExpiry); err != nil {
		return UpdateIndex{}, err
	}
	return idx, nil
}

// ValidateUpdateIndex enforces schema version, anti-replay sequence, optional freshness deadline, and channel integrity.
func ValidateUpdateIndex(idx UpdateIndex, expectedChannel string, now time.Time, minSequence uint64, requireExpiry bool) error {
	if idx.SchemaVersion != FeedSchemaVersion {
		return NewError(ErrInvalidContract, "unsupported update index schemaVersion")
	}
	if idx.Sequence < minSequence {
		return NewError(ErrReplaySequence, "update index sequence regressed below recorded watermark")
	}
	if requireExpiry && (idx.ExpiresAt == nil || idx.ExpiresAt.IsZero()) {
		return NewError(ErrExpiredFeed, "update index requires expiresAt timestamp under active policy")
	}
	if idx.ExpiresAt != nil && !idx.ExpiresAt.IsZero() && !now.IsZero() && now.After(*idx.ExpiresAt) {
		return NewError(ErrExpiredFeed, "update index has expired")
	}
	if len(idx.Channels) == 0 {
		return NewError(ErrInvalidContract, "update index declares no channels")
	}
	if expectedChannel != "" {
		if _, ok := idx.Channels[expectedChannel]; !ok {
			return NewError(ErrInvalidContract, "requested channel absent from update index")
		}
	}
	for chName, ch := range idx.Channels {
		if !ValidChannelName(chName) {
			return NewError(ErrInvalidContract, "invalid channel identifier in update index")
		}
		if _, err := ParseSemVer(ch.LatestVersion); err != nil {
			return NewError(ErrInvalidContract, "invalid latestVersion in channel entry")
		}
		hasManifestURL := strings.TrimSpace(ch.ManifestURL) != ""
		hasInline := len(ch.Releases) > 0
		if !hasManifestURL && !hasInline {
			return NewError(ErrInvalidContract, "channel entry must provide inline releases or manifestUrl")
		}
		if hasManifestURL && ch.SHA256 != "" {
			if _, ok := ParseSHA256Digest(ch.SHA256); !ok {
				return NewError(ErrInvalidContract, "invalid sha256 on channel manifestUrl")
			}
		}
		if hasInline {
			if err := validateReleaseSlice(ch.Releases, ch.LatestVersion); err != nil {
				return err
			}
		}
	}
	return nil
}

// ParseAndValidateChannelManifest decodes and validates a delegated ChannelManifest document.
func ParseAndValidateChannelManifest(raw []byte, expectedChannel string) (ChannelManifest, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var cm ChannelManifest
	if err := dec.Decode(&cm); err != nil || dec.More() {
		return ChannelManifest{}, NewError(ErrInvalidContract, "malformed channel manifest JSON")
	}
	if cm.SchemaVersion != FeedSchemaVersion {
		return ChannelManifest{}, NewError(ErrInvalidContract, "unsupported channel manifest schemaVersion")
	}
	if !ValidChannelName(cm.Channel) || (expectedChannel != "" && cm.Channel != expectedChannel) {
		return ChannelManifest{}, NewError(ErrInvalidContract, "channel manifest channel mismatch")
	}
	if _, err := ParseSemVer(cm.LatestVersion); err != nil {
		return ChannelManifest{}, NewError(ErrInvalidContract, "invalid latestVersion in channel manifest")
	}
	if err := validateReleaseSlice(cm.Releases, cm.LatestVersion); err != nil {
		return ChannelManifest{}, err
	}
	return cm, nil
}

func validateReleaseSlice(releases []ReleaseEntry, latestVersion string) error {
	if len(releases) == 0 {
		return NewError(ErrInvalidContract, "release list is empty")
	}
	wantLatestSV, err := ParseSemVer(latestVersion)
	if err != nil {
		return NewError(ErrInvalidContract, "invalid latestVersion")
	}
	foundLatest := false
	seenVersions := make(map[string]bool, len(releases))
	for _, r := range releases {
		sv, err := ParseSemVer(r.Version)
		if err != nil {
			return NewError(ErrInvalidContract, "invalid release version")
		}
		canon := sv.CoreString()
		if seenVersions[canon] {
			return NewError(ErrInvalidContract, "duplicate release version in channel")
		}
		seenVersions[canon] = true
		if CompareSemVer(sv, wantLatestSV) == 0 {
			foundLatest = true
		}
		if err := validatePolicy(r.Policy); err != nil {
			return err
		}
		if len(r.Resources) == 0 {
			return NewError(ErrInvalidContract, "release declares no resources")
		}
		seenResIDs := make(map[string]bool, len(r.Resources))
		for _, res := range r.Resources {
			if err := ValidateResourceSpec(res); err != nil {
				return err
			}
			if seenResIDs[res.ID] {
				return NewError(ErrInvalidContract, "duplicate resource id in release")
			}
			seenResIDs[res.ID] = true
		}
	}
	if !foundLatest {
		return NewError(ErrInvalidContract, "latestVersion absent from releases list")
	}
	return nil
}

func validatePolicy(p ReleasePolicy) error {
	switch p.Urgency {
	case "", "routine", "recommended", "critical_security":
	default:
		return NewError(ErrInvalidContract, "invalid policy urgency")
	}
	if p.Rollout != nil && (p.Rollout.Percentage < 0 || p.Rollout.Percentage > 100) {
		return NewError(ErrInvalidContract, "rollout percentage must be within [0, 100]")
	}
	if p.Retracted != nil && p.Retracted.RedirectVersion != "" {
		if _, err := ParseSemVer(p.Retracted.RedirectVersion); err != nil {
			return NewError(ErrInvalidContract, "invalid retracted redirectVersion")
		}
	}
	c := p.Constraints
	for _, ver := range []string{c.MinUpgradeFrom, c.SteppingStone, c.MinRollbackVersion} {
		if ver != "" {
			if _, err := ParseSemVer(ver); err != nil {
				return NewError(ErrInvalidContract, "invalid semantic version in policy constraints")
			}
		}
	}
	for _, blocked := range c.BlockedFromVersions {
		if _, err := ParseSemVer(blocked); err != nil {
			return NewError(ErrInvalidContract, "invalid semantic version in blockedFromVersions")
		}
	}
	switch p.Orchestration.FailureAction {
	case "", "rollback_applied", "halt":
	default:
		return NewError(ErrInvalidContract, "invalid orchestration failureAction")
	}
	return nil
}

// ValidateResourceSpec validates a single ResourceSpec entry's fields, format, digest, and extraction descriptor.
func ValidateResourceSpec(res ResourceSpec) error {
	if !ValidComponentIdentifier(res.ID) || !ValidComponentIdentifier(res.Component) {
		return NewError(ErrInvalidContract, "invalid resource id or component identifier")
	}
	switch res.Kind {
	case "executable", "bundle", "archive_set", "auxiliary":
	default:
		return NewError(ErrInvalidContract, "unsupported resource kind")
	}
	if res.Version != "" {
		if _, err := ParseSemVer(res.Version); err != nil {
			return NewError(ErrInvalidContract, "invalid resource version")
		}
	}
	if strings.TrimSpace(res.URL) == "" && len(res.URLs) == 0 {
		return NewError(ErrInvalidContract, "resource missing download url or urls")
	}
	if _, ok := ParseSHA256Digest(res.Digest); !ok || res.Size <= 0 {
		return NewError(ErrInvalidContract, "resource missing valid sha256 digest or positive size")
	}
	switch res.Format {
	case "raw", "tar.gz", "tar.zst", "zip":
	default:
		return NewError(ErrInvalidContract, "unsupported resource packaging format")
	}
	if res.Extract.StripComponents < 0 || res.Extract.StripComponents > 8 {
		return NewError(ErrInvalidContract, "invalid extract stripComponents")
	}
	switch res.Extract.Mode {
	case "":
		if res.Format != "raw" && res.Kind == "executable" && res.Extract.Entry == "" && len(res.Extract.Binaries) == 0 {
			return NewError(ErrInvalidContract, "archived executable resource requires extract.entry or extract.binaries")
		}
	case "single_file":
		if res.Format != "raw" && !SafeArchiveEntryPath(res.Extract.Entry) {
			return NewError(ErrInvalidContract, "single_file extract requires safe relative entry path")
		}
	case "multi_binary":
		if res.Format == "raw" || len(res.Extract.Binaries) == 0 {
			return NewError(ErrInvalidContract, "multi_binary extract requires archive format and binaries list")
		}
		if err := validateBinarySpecs(res.Extract.Binaries); err != nil {
			return err
		}
	case "directory":
		if res.Format == "raw" {
			return NewError(ErrInvalidContract, "directory extract requires archive format")
		}
	default:
		return NewError(ErrInvalidContract, "unsupported extract mode")
	}
	if len(res.Extract.Binaries) > 0 && res.Extract.Mode != "multi_binary" {
		if err := validateBinarySpecs(res.Extract.Binaries); err != nil {
			return err
		}
	}
	return nil
}

func validateBinarySpecs(bins []BinarySpec) error {
	seenFiles := make(map[string]bool, len(bins))
	for _, b := range bins {
		if !ValidComponentIdentifier(b.Command) || !SafeFlatFilename(b.File) || b.Bytes <= 0 {
			return NewError(ErrInvalidContract, "invalid binary specification")
		}
		if _, ok := ParseSHA256Digest(b.SHA256); !ok {
			return NewError(ErrInvalidContract, "invalid binary sha256")
		}
		if b.Entry != "" && !SafeArchiveEntryPath(b.Entry) {
			return NewError(ErrInvalidContract, "invalid binary archive entry path")
		}
		if seenFiles[b.File] {
			return NewError(ErrInvalidContract, "duplicate binary output filename")
		}
		seenFiles[b.File] = true
	}
	return nil
}

// ValidateGenerationRecord checks a locally installed host generation record.
func ValidateGenerationRecord(rec GenerationRecord, expectedVersion string, expectedTarget TargetPlatform) error {
	if rec.Format != GenerationRecordFormat {
		return NewError(ErrInvalidContract, "unsupported generation record format")
	}
	sv, err := ParseSemVer(rec.Version)
	if err != nil {
		return NewError(ErrInvalidContract, "invalid generation version")
	}
	if expectedVersion != "" {
		wantSV, err := ParseSemVer(expectedVersion)
		if err != nil || CompareSemVer(sv, wantSV) != 0 {
			return NewError(ErrInvalidContract, "generation version mismatch")
		}
	}
	if expectedTarget.OS != "" && (rec.Target.OS != expectedTarget.OS || rec.Target.Arch != expectedTarget.Arch) {
		return NewError(ErrInvalidContract, "generation target platform mismatch")
	}
	if len(rec.Binaries) == 0 {
		return NewError(ErrInvalidContract, "generation contains no binaries")
	}
	return validateBinarySpecs(rec.Binaries)
}

func selectorMatchesField(pattern, actual string) (matched bool, exact bool) {
	p := strings.TrimSpace(pattern)
	if p == "" || p == "*" || strings.EqualFold(p, "any") {
		return true, false
	}
	if actual == "" {
		return false, false
	}
	if p == actual {
		return true, true
	}
	return false, false
}

// MatchResource selects the unique highest-specificity ResourceSpec matching coords.
// Fail-closed: any specified selector field that coords does not satisfy disqualifies the entry.
func MatchResource(resources []ResourceSpec, coords RuntimeCoordinates) (ResourceSpec, bool, error) {
	if strings.TrimSpace(coords.Component) == "" {
		return ResourceSpec{}, false, NewError(ErrInvalidContract, "empty target component in match coordinates")
	}
	bestScore := -1
	var best ResourceSpec
	tied := false

	for _, res := range resources {
		if res.Component != coords.Component {
			continue
		}
		okOS, exactOS := selectorMatchesField(res.Match.OS, coords.OS)
		if !okOS {
			continue
		}
		okArch, exactArch := selectorMatchesField(res.Match.Arch, coords.Arch)
		if !okArch {
			continue
		}
		okProf, exactProf := selectorMatchesField(res.Match.Profile, coords.Profile)
		if !okProf {
			continue
		}
		labelsOK := true
		exactLabels := 0
		for k, wantV := range res.Match.Labels {
			gotV := ""
			if coords.Labels != nil {
				gotV = coords.Labels[k]
			}
			okL, exactL := selectorMatchesField(wantV, gotV)
			if !okL {
				labelsOK = false
				break
			}
			if exactL {
				exactLabels++
			}
		}
		if !labelsOK {
			continue
		}
		score := 0
		if exactOS {
			score += 4
		}
		if exactArch {
			score += 4
		}
		if exactProf {
			score += 2
		}
		score += exactLabels

		if score > bestScore {
			bestScore = score
			best = res
			tied = false
		} else if score == bestScore {
			tied = true
		}
	}
	if bestScore < 0 {
		return ResourceSpec{}, false, nil
	}
	if tied {
		return ResourceSpec{}, false, NewError(ErrAmbiguousResource, "multiple resources matched runtime coordinates with identical specificity")
	}
	return best, true, nil
}

// EvaluateRollout computes a deterministic sticky hash bucket in basis points [0, 9999]
// and reports whether nodeID is eligible under policy.
func EvaluateRollout(nodeID string, version string, policy *RolloutPolicy, manualBypass bool) (eligible bool, bucketBp int) {
	if policy == nil || policy.Percentage >= 100 {
		return true, 0
	}
	if policy.Percentage <= 0 {
		if manualBypass && policy.AllowManualBypass {
			return true, 0
		}
		return false, 0
	}
	seed := strings.TrimSpace(policy.Seed)
	if seed == "" {
		seed = strings.TrimSpace(version)
	}
	sum := sha256.Sum256([]byte(strings.TrimSpace(nodeID) + ":" + seed))
	bucket := int(binary.BigEndian.Uint64(sum[:8]) % 10000)
	if manualBypass && policy.AllowManualBypass {
		return true, bucket
	}
	return bucket < policy.Percentage*100, bucket
}

// ActionKind classifies a version transition direction.
type ActionKind string

const (
	ActionSameVersion ActionKind = "none"
	ActionUpgrade     ActionKind = "upgrade"
	ActionRollback    ActionKind = "rollback"
)

// CompatibilityIssue describes why a version transition is disallowed.
type CompatibilityIssue uint8

const (
	CompatOK CompatibilityIssue = iota
	CompatSameVersion
	CompatInvalidVersion
	CompatUpgradeBaseTooOld
	CompatBlockedSourceVersion
	CompatReleaseRetracted
	CompatRollbackBlockedBySchema
)

// EvaluateTransition checks whether transitioning from currentVersion to candidateVersion is permitted by policy.
func EvaluateTransition(currentVersion string, currentMinRollback string, candidateVersion string, policy ReleasePolicy) (ActionKind, CompatibilityIssue) {
	cur, err := ParseSemVer(currentVersion)
	if err != nil {
		return ActionSameVersion, CompatInvalidVersion
	}
	cand, err := ParseSemVer(candidateVersion)
	if err != nil {
		return ActionSameVersion, CompatInvalidVersion
	}
	isDevBootstrap := cur.Major == 0 && cur.Minor == 0 && cur.Patch == 0 && cur.PreRelease == "dev"
	cmp := CompareSemVer(cand, cur)
	if cmp == 0 {
		return ActionSameVersion, CompatSameVersion
	}
	if policy.Retracted != nil && policy.Retracted.Active {
		if cmp > 0 {
			return ActionUpgrade, CompatReleaseRetracted
		}
		return ActionRollback, CompatReleaseRetracted
	}
	if cmp > 0 {
		if !isDevBootstrap {
			for _, blocked := range policy.Constraints.BlockedFromVersions {
				if bSV, bErr := ParseSemVer(blocked); bErr == nil && CompareSemVer(cur, bSV) == 0 {
					return ActionUpgrade, CompatBlockedSourceVersion
				}
			}
			if policy.Constraints.MinUpgradeFrom != "" {
				minFrom, err := ParseSemVer(policy.Constraints.MinUpgradeFrom)
				if err != nil || CompareSemVer(cur, minFrom) < 0 {
					return ActionUpgrade, CompatUpgradeBaseTooOld
				}
			}
		}
		return ActionUpgrade, CompatOK
	}
	if currentMinRollback != "" {
		minRb, err := ParseSemVer(currentMinRollback)
		if err != nil || CompareSemVer(cand, minRb) < 0 {
			return ActionRollback, CompatRollbackBlockedBySchema
		}
	}
	return ActionRollback, CompatOK
}

// ValidChannelName checks whether channel uses safe lowercase identifier characters.
func ValidChannelName(channel string) bool {
	if len(channel) == 0 || len(channel) > 32 {
		return false
	}
	for i := 0; i < len(channel); i++ {
		c := channel[i]
		isLower := c >= 'a' && c <= 'z'
		isDigit := c >= '0' && c <= '9'
		if !isLower && !isDigit && !(c == '-' && i > 0 && i < len(channel)-1) {
			return false
		}
	}
	return true
}

// ValidComponentIdentifier validates component, resource, or target identifiers (lowercase alphanumeric, '.', '_', '-').
func ValidComponentIdentifier(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		isLower := c >= 'a' && c <= 'z'
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isLower && !isDigit {
			return false
		}
		if !isLower && !isDigit && c != '-' && c != '_' && c != '.' {
			return false
		}
	}
	return true
}

// ValidSHA256Hex reports whether s is a 64-character lowercase hexadecimal SHA-256 digest.
func ValidSHA256Hex(s string) bool {
	return len(s) == 64 && isLowerHex(s)
}

// SafeFlatFilename ensures file is a plain single-segment filename without path separators or traversal.
func SafeFlatFilename(file string) bool {
	if file == "" || file == "." || file == ".." || len(file) > 128 {
		return false
	}
	return !strings.ContainsAny(file, `/\:`)
}

// SafeArchiveEntryPath ensures an entry path inside an archive is clean, relative, and free of parent traversal.
func SafeArchiveEntryPath(p string) bool {
	if p == "" || len(p) > 256 || strings.HasPrefix(p, "/") || strings.Contains(p, `\`) || strings.Contains(p, ":") {
		return false
	}
	for seg := range strings.SplitSeq(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}
