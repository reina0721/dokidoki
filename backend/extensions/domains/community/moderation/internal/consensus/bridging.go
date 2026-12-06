// Package consensus implements the Cross-Perspective Bridging Consensus algorithm
// for Community Notes so partisan single-cluster brigading cannot publish a note.
package consensus

import (
	"math"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

// Params bounds the publication thresholds loaded from runtimecfg "moderation".
type Params struct {
	MinRaters              int
	MinHelpfulRatio        float64
	MinClusterHelpfulRatio float64
}

// Outcome captures the deterministic bridging consensus decision and cluster breakdown.
type Outcome struct {
	Status             string
	TotalRaters        int
	HelpfulCount       int
	SomewhatCount      int
	NotHelpfulCount    int
	TotalHelpfulRatio  float64
	GroupACount        int
	GroupAHelpfulRatio float64
	GroupBCount        int
	GroupBHelpfulRatio float64
	Polarities         map[string]float64
}

func signedScore(helpfulness string) float64 {
	switch helpfulness {
	case api.RatingHelpful:
		return 1.0
	case api.RatingSomewhatHelpful:
		return 0.25
	case api.RatingNotHelpful:
		return -1.0
	default:
		return 0.0
	}
}

func helpfulWeight(helpfulness string) float64 {
	switch helpfulness {
	case api.RatingHelpful:
		return 1.0
	case api.RatingSomewhatHelpful:
		return 0.5
	default:
		return 0.0
	}
}

func clampFactor(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	if v < -1.0 {
		return -1.0
	}
	if v > 1.0 {
		return 1.0
	}
	return v
}

// ComputePolarities estimates each rater's 1D viewpoint factor in [-1.0, +1.0]
// from the centered co-rating agreement covariance matrix across historical notes
// (excluding excludeNoteID so a single target note cannot fabricate its own clusters),
// overlaying any explicit per-rater factor scores when provided.
func ComputePolarities(history []api.CommunityNoteRating, excludeNoteID string) map[string]float64 {
	explicit := make(map[string]float64)
	byNote := make(map[string][]api.CommunityNoteRating)
	raterSet := make(map[string]struct{})

	for _, r := range history {
		rid := strings.TrimSpace(r.RaterAccountID)
		if rid == "" {
			continue
		}
		if r.FactorScore != nil {
			explicit[rid] = clampFactor(*r.FactorScore)
		}
		if excludeNoteID != "" && r.NoteID == excludeNoteID {
			continue
		}
		byNote[r.NoteID] = append(byNote[r.NoteID], r)
		raterSet[rid] = struct{}{}
	}

	polarities := make(map[string]float64, len(raterSet)+len(explicit))

	if len(raterSet) >= 2 && len(byNote) > 0 {
		raters := make([]string, 0, len(raterSet))
		for rid := range raterSet {
			raters = append(raters, rid)
		}
		slices.Sort(raters)
		idxOf := make(map[string]int, len(raters))
		for i, rid := range raters {
			idxOf[rid] = i
		}
		n := len(raters)

		// Build symmetric rater-rater agreement covariance C = M * M^T over note-centered ratings.
		cov := make([]float64, n*n)
		for _, noteRatings := range byNote {
			if len(noteRatings) < 2 {
				continue
			}
			// Deduplicate per note deterministically.
			dedup := make(map[int]float64, len(noteRatings))
			for _, r := range noteRatings {
				idx, ok := idxOf[strings.TrimSpace(r.RaterAccountID)]
				if !ok {
					continue
				}
				dedup[idx] = signedScore(r.Helpfulness)
			}
			if len(dedup) < 2 {
				continue
			}
			sum := 0.0
			for _, s := range dedup {
				sum += s
			}
			mean := sum / float64(len(dedup))

			type entry struct {
				idx int
				val float64
			}
			centered := make([]entry, 0, len(dedup))
			for idx, s := range dedup {
				d := s - mean
				if math.Abs(d) > 1e-12 {
					centered = append(centered, entry{idx: idx, val: d})
				}
			}
			for i := 0; i < len(centered); i++ {
				ci := centered[i]
				for j := i; j < len(centered); j++ {
					cj := centered[j]
					prod := ci.val * cj.val
					cov[ci.idx*n+cj.idx] += prod
					if ci.idx != cj.idx {
						cov[cj.idx*n+ci.idx] += prod
					}
				}
			}
		}

		// Pick the row with highest squared L2 norm as deterministic power-iteration seed
		// (avoids landing in the nullspace of centered covariance matrices).
		bestRow := -1
		bestNormSq := 1e-12
		for i := 0; i < n; i++ {
			rowNormSq := 0.0
			base := i * n
			for j := 0; j < n; j++ {
				v := cov[base+j]
				rowNormSq += v * v
			}
			if rowNormSq > bestNormSq {
				bestNormSq = rowNormSq
				bestRow = i
			}
		}

		if bestRow >= 0 {
			vec := make([]float64, n)
			norm := math.Sqrt(bestNormSq)
			for j := 0; j < n; j++ {
				vec[j] = cov[bestRow*n+j] / norm
			}
			next := make([]float64, n)
			for iter := 0; iter < 64; iter++ {
				nextNormSq := 0.0
				for i := 0; i < n; i++ {
					acc := 0.0
					base := i * n
					for j := 0; j < n; j++ {
						acc += cov[base+j] * vec[j]
					}
					next[i] = acc
					nextNormSq += acc * acc
				}
				if nextNormSq <= 1e-18 {
					break
				}
				inv := 1.0 / math.Sqrt(nextNormSq)
				diffSq := 0.0
				for i := 0; i < n; i++ {
					nv := next[i] * inv
					d := nv - vec[i]
					diffSq += d * d
					vec[i] = nv
				}
				if diffSq < 1e-14 {
					break
				}
			}

			// Canonicalize sign so the first non-zero rater in lexicographic order is negative (groupA).
			sign := 1.0
			for i := 0; i < n; i++ {
				if math.Abs(vec[i]) > 1e-9 {
					if vec[i] > 0 {
						sign = -1.0
					}
					break
				}
			}
			maxAbs := 0.0
			for i := 0; i < n; i++ {
				vec[i] *= sign
				if a := math.Abs(vec[i]); a > maxAbs {
					maxAbs = a
				}
			}
			if maxAbs > 1e-12 {
				for i, rid := range raters {
					polarities[rid] = clampFactor(vec[i] / maxAbs)
				}
			}
		}
	}

	// Explicit factor scores always override graph-inferred scores.
	for rid, score := range explicit {
		polarities[rid] = score
	}
	return polarities
}

// Evaluate partitions raters on noteID into perspective clusters (groupA < 0, groupB >= 0)
// and determines whether the note achieves cross-perspective bridging consensus.
func Evaluate(noteID string, noteRatings []api.CommunityNoteRating, history []api.CommunityNoteRating, params Params) Outcome {
	if params.MinRaters < 2 {
		params.MinRaters = 5
	}
	if params.MinHelpfulRatio <= 0.5 || params.MinHelpfulRatio > 1.0 {
		params.MinHelpfulRatio = 0.70
	}
	if params.MinClusterHelpfulRatio <= 0.5 || params.MinClusterHelpfulRatio > 1.0 {
		params.MinClusterHelpfulRatio = 0.60
	}

	polarities := ComputePolarities(history, noteID)

	// Deduplicate ratings for this note by raterAccountID.
	latestByRater := make(map[string]api.CommunityNoteRating, len(noteRatings))
	for _, r := range noteRatings {
		rid := strings.TrimSpace(r.RaterAccountID)
		if rid == "" {
			continue
		}
		latestByRater[rid] = r
		if r.FactorScore != nil {
			polarities[rid] = clampFactor(*r.FactorScore)
		}
	}

	out := Outcome{
		Status:     api.NoteStatusNeedsMoreRatings,
		Polarities: polarities,
	}
	if len(latestByRater) == 0 {
		return out
	}

	var totalWeighted, groupAWeighted, groupBWeighted float64
	for rid, r := range latestByRater {
		out.TotalRaters++
		w := helpfulWeight(r.Helpfulness)
		totalWeighted += w
		switch r.Helpfulness {
		case api.RatingHelpful:
			out.HelpfulCount++
		case api.RatingSomewhatHelpful:
			out.SomewhatCount++
		case api.RatingNotHelpful:
			out.NotHelpfulCount++
		}

		polarity := polarities[rid]
		if polarity < 0 {
			out.GroupACount++
			groupAWeighted += w
		} else {
			out.GroupBCount++
			groupBWeighted += w
		}
	}

	out.TotalHelpfulRatio = totalWeighted / float64(out.TotalRaters)
	if out.GroupACount > 0 {
		out.GroupAHelpfulRatio = groupAWeighted / float64(out.GroupACount)
	}
	if out.GroupBCount > 0 {
		out.GroupBHelpfulRatio = groupBWeighted / float64(out.GroupBCount)
	}

	// Bridging Consensus: requires sufficient helpful raters, overall helpful ratio,
	// AND independent supermajority agreement in BOTH distinct perspective clusters.
	if out.HelpfulCount >= params.MinRaters &&
		out.TotalHelpfulRatio >= params.MinHelpfulRatio &&
		out.GroupACount > 0 && out.GroupAHelpfulRatio >= params.MinClusterHelpfulRatio &&
		out.GroupBCount > 0 && out.GroupBHelpfulRatio >= params.MinClusterHelpfulRatio {
		out.Status = api.NoteStatusHelpful
		return out
	}

	// Cross-perspective rejection when clearly rated not helpful across active clusters.
	notHelpfulCeiling := 1.0 - params.MinHelpfulRatio
	clusterCeiling := 1.0 - params.MinClusterHelpfulRatio
	if out.TotalRaters >= params.MinRaters &&
		out.TotalHelpfulRatio <= notHelpfulCeiling &&
		(out.GroupACount == 0 || out.GroupAHelpfulRatio <= clusterCeiling) &&
		(out.GroupBCount == 0 || out.GroupBHelpfulRatio <= clusterCeiling) {
		out.Status = api.NoteStatusNotHelpful
		return out
	}

	return out
}
