package store

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
)

const (
	peerRecCacheName       = "relationships-peer-rec"
	peerRecCacheMaxEntries = 4096
	peerRecMaxSeeds        = 200
	peerRecRawCandidateCap = 200
	mutualQueryChunkSize   = 500
	mutualBlockCheckCap    = 500
)

// NewPeerRecCache opens the bounded L1 cache namespace for 2-hop peer recommendations.
func NewPeerRecCache(factory hotcache.Factory) (hotcache.Namespace, error) {
	if factory == nil {
		return nil, nil
	}
	return factory.Namespace(hotcache.Spec{
		Name:       peerRecCacheName,
		MaxEntries: peerRecCacheMaxEntries,
		DefaultTTL: time.Duration(DefaultPeerRecommendCacheSeconds) * time.Second,
	})
}

func (s *Store) invalidatePeerRec(accountID string) {
	if s == nil || s.PeerRecCache == nil || accountID == "" {
		return
	}
	s.PeerRecCache.Delete(accountID)
}

// ListFriends returns a paginated list of mutual non-whisper follows for viewerAccountID,
// hydrated with profile cards and viewer-specific private aliases.
func (s *Store) ListFriends(ctx context.Context, q api.FriendsQuery) ([]api.RelationUser, int64, error) {
	if q.ViewerAccountID == "" {
		return []api.RelationUser{}, 0, nil
	}
	page := q.Page
	if page < 1 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	col, err := s.followingsCol()
	if err != nil {
		return nil, 0, err
	}
	type outgoingRow struct {
		FollowingUUID string `store:"followingUuid"`
		RelationType  string `store:"relationType"`
		FollowingType string `store:"followingType"`
		CreatedAt     int64  `store:"followingCreateTime"`
	}
	var outgoing []outgoingRow
	if err := col.Find(
		ctx,
		publicEdgeFilter(datastore.Eq("followerUuid", q.ViewerAccountID)),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Desc("followingCreateTime"), datastore.Desc("_id")},
			Projection: []string{"followingUuid", "relationType", "followingType", "followingCreateTime"},
		},
		&outgoing,
	); err != nil {
		return nil, 0, err
	}
	if len(outgoing) == 0 {
		return []api.RelationUser{}, 0, nil
	}

	peerIDs := make([]string, 0, len(outgoing))
	for _, r := range outgoing {
		if r.FollowingUUID != "" {
			peerIDs = append(peerIDs, r.FollowingUUID)
		}
	}
	reverseSet := make(map[string]bool, len(peerIDs))
	type revRow struct {
		FollowerUUID string `store:"followerUuid"`
	}
	for start := 0; start < len(peerIDs); start += mutualQueryChunkSize {
		end := min(start+mutualQueryChunkSize, len(peerIDs))
		var revs []revRow
		if err := col.Find(
			ctx,
			publicEdgeFilter(datastore.And(
				datastore.In("followerUuid", peerIDs[start:end]),
				datastore.Eq("followingUuid", q.ViewerAccountID),
			)),
			datastore.FindOptions{Projection: []string{"followerUuid"}},
			&revs,
		); err != nil {
			return nil, 0, err
		}
		for _, r := range revs {
			if r.FollowerUUID != "" {
				reverseSet[r.FollowerUUID] = true
			}
		}
	}

	mutualRows := make([]outgoingRow, 0, len(reverseSet))
	for _, r := range outgoing {
		if reverseSet[r.FollowingUUID] {
			mutualRows = append(mutualRows, r)
		}
	}
	total := int64(len(mutualRows))
	if total == 0 {
		return []api.RelationUser{}, 0, nil
	}
	skip := (page - 1) * pageSize
	if skip >= len(mutualRows) {
		return []api.RelationUser{}, total, nil
	}
	end := min(skip+pageSize, len(mutualRows))
	rows := mutualRows[skip:end]
	out := make([]api.RelationUser, 0, len(rows))
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.FollowingUUID)
		out = append(out, api.RelationUser{
			AccountID:    row.FollowingUUID,
			FollowedAt:   row.CreatedAt,
			RelationType: NormalizeRelationType(row.RelationType, row.FollowingType),
			IsMutual:     true,
		})
	}
	s.hydrateRelationUsers(ctx, q.ViewerAccountID, out, ids)
	return out, total, nil
}

// ListMutualFollows computes the intersection of accounts the viewer publicly follows
// (normal/special) and accounts publicly following targetUID (normal/special),
// excluding blocked accounts, and returns totalCount plus paginated preview cards.
func (s *Store) ListMutualFollows(ctx context.Context, q api.MutualFollowsQuery) (api.MutualFollowsResult, error) {
	target, err := s.resolveTarget(ctx, q.TargetUID)
	if err != nil {
		return api.MutualFollowsResult{}, err
	}
	if q.ViewerAccountID == "" {
		return api.MutualFollowsResult{TargetUID: target.UID, TotalCount: 0, Users: []api.RelationUser{}}, nil
	}
	if err := s.checkPrivacy(ctx, target.AccountID, q.ViewerAccountID, "followers"); err != nil {
		return api.MutualFollowsResult{}, err
	}
	page := q.Page
	if page < 1 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	blockedSet, err := s.loadViewerBlockedAuthors(ctx, q.ViewerAccountID)
	if err != nil {
		return api.MutualFollowsResult{}, err
	}
	if blockedSet[target.AccountID] {
		return api.MutualFollowsResult{TargetUID: target.UID, TotalCount: 0, Users: []api.RelationUser{}}, nil
	}
	if s.Blocking != nil && q.ViewerAccountID != target.AccountID {
		blocked, byOther, _, bErr := s.Blocking.BlockRelations(ctx, q.ViewerAccountID, target.AccountID, target.UID)
		if bErr != nil {
			return api.MutualFollowsResult{}, bErr
		}
		if blocked || byOther {
			return api.MutualFollowsResult{TargetUID: target.UID, TotalCount: 0, Users: []api.RelationUser{}}, nil
		}
	}

	col, err := s.followingsCol()
	if err != nil {
		return api.MutualFollowsResult{}, err
	}
	policy := LoadRuntimePolicy(ctx, s.RuntimeCfg, s.MaxFollowing)
	viewerLimit := int64(max(policy.MaxFollowing, DefaultMaxFollowing))

	// 1. Collect viewer's public (normal/special) followings.
	var viewerRows []struct {
		FollowingUUID string `store:"followingUuid"`
		RelationType  string `store:"relationType"`
		FollowingType string `store:"followingType"`
	}
	if err := col.Find(
		ctx,
		publicEdgeFilter(datastore.Eq("followerUuid", q.ViewerAccountID)),
		datastore.FindOptions{
			Projection: []string{"followingUuid", "relationType", "followingType"},
			Limit:      viewerLimit,
		},
		&viewerRows,
	); err != nil {
		return api.MutualFollowsResult{}, err
	}
	viewerRelType := make(map[string]string, len(viewerRows))
	candidates := make([]string, 0, len(viewerRows))
	for _, row := range viewerRows {
		id := row.FollowingUUID
		if id == "" || id == q.ViewerAccountID || id == target.AccountID || blockedSet[id] {
			continue
		}
		viewerRelType[id] = NormalizeRelationType(row.RelationType, row.FollowingType)
		candidates = append(candidates, id)
	}
	if len(candidates) == 0 {
		return api.MutualFollowsResult{TargetUID: target.UID, TotalCount: 0, Users: []api.RelationUser{}}, nil
	}

	// 2. Intersect with target's public (normal/special) followers via unique edge index.
	type matchedEdge struct {
		accountID  string
		followedAt int64
	}
	var intersected []matchedEdge
	for start := 0; start < len(candidates); start += mutualQueryChunkSize {
		end := min(start+mutualQueryChunkSize, len(candidates))
		chunk := candidates[start:end]
		var rows []struct {
			FollowerUUID string `store:"followerUuid"`
			CreatedAt    int64  `store:"followingCreateTime"`
		}
		if err := col.Find(
			ctx,
			publicEdgeFilter(datastore.And(
				datastore.In("followerUuid", chunk),
				datastore.Eq("followingUuid", target.AccountID),
			)),
			datastore.FindOptions{Projection: []string{"followerUuid", "followingCreateTime"}},
			&rows,
		); err != nil {
			return api.MutualFollowsResult{}, err
		}
		for _, row := range rows {
			if row.FollowerUUID != "" {
				intersected = append(intersected, matchedEdge{
					accountID:  row.FollowerUUID,
					followedAt: row.CreatedAt,
				})
			}
		}
	}
	if len(intersected) == 0 {
		return api.MutualFollowsResult{TargetUID: target.UID, TotalCount: 0, Users: []api.RelationUser{}}, nil
	}

	// Deterministic ordering: most recent follow of target first, then lexical account ID.
	slices.SortFunc(intersected, func(a, b matchedEdge) int {
		if a.followedAt != b.followedAt {
			if a.followedAt > b.followedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(a.accountID, b.accountID)
	})

	// 3. Exclude any bidirectional blocks via Blocking port (handles byOther and test doubles).
	filtered := intersected
	if s.Blocking != nil {
		filtered = make([]matchedEdge, 0, len(intersected))
		checked := 0
		for _, item := range intersected {
			if checked < mutualBlockCheckCap {
				checked++
				blocked, byOther, hidden, bErr := s.Blocking.BlockRelations(ctx, q.ViewerAccountID, item.accountID, 0)
				if bErr != nil {
					return api.MutualFollowsResult{}, bErr
				}
				if blocked || byOther || hidden {
					continue
				}
			}
			filtered = append(filtered, item)
		}
	}

	totalCount := int64(len(filtered))
	skip := (page - 1) * pageSize
	if skip >= len(filtered) {
		return api.MutualFollowsResult{TargetUID: target.UID, TotalCount: totalCount, Users: []api.RelationUser{}}, nil
	}
	end := min(skip+pageSize, len(filtered))
	sliceRows := filtered[skip:end]

	out := make([]api.RelationUser, 0, len(sliceRows))
	ids := make([]string, 0, len(sliceRows))
	for _, row := range sliceRows {
		ids = append(ids, row.accountID)
		out = append(out, api.RelationUser{
			AccountID:    row.accountID,
			FollowedAt:   row.followedAt,
			RelationType: viewerRelType[row.accountID],
		})
	}
	s.hydrateRelationUsers(ctx, q.ViewerAccountID, out, ids)
	return api.MutualFollowsResult{
		TargetUID:  target.UID,
		TotalCount: totalCount,
		Users:      out,
	}, nil
}

// RecommendPeople computes 2-hop co-follow peer recommendations for viewerAccountID,
// ranked by co-follow overlap score + mutual friend count + special follow weight,
// with bounded per-viewer caching via hotcache and TTL/limit via runtimecfg.
func (s *Store) RecommendPeople(ctx context.Context, viewerAccountID string, limit int) ([]api.RecommendedPerson, error) {
	if viewerAccountID == "" {
		return []api.RecommendedPerson{}, nil
	}
	policy := LoadRuntimePolicy(ctx, s.RuntimeCfg, s.MaxFollowing)
	effectiveLimit := limit
	if effectiveLimit <= 0 {
		effectiveLimit = policy.PeerRecommendLimit
	}
	if effectiveLimit > MaxPeerRecommendCandidates {
		effectiveLimit = MaxPeerRecommendCandidates
	}

	ttl := time.Duration(policy.PeerRecommendCacheSeconds) * time.Second
	if ttl <= 0 {
		// Negative TTL tells hotcache to bypass caching while still coalescing concurrent loads.
		ttl = -1
	}

	all, err := hotcache.GetOrLoadWithTTL(ctx, s.PeerRecCache, viewerAccountID, func(loadCtx context.Context) ([]api.RecommendedPerson, time.Duration, error) {
		items, err := s.computePeerRecommendations(loadCtx, viewerAccountID, policy)
		if err != nil {
			return nil, ttl, err
		}
		return items, ttl, nil
	})
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return []api.RecommendedPerson{}, nil
	}
	if len(all) > effectiveLimit {
		return slices.Clone(all[:effectiveLimit]), nil
	}
	return slices.Clone(all), nil
}

func (s *Store) computePeerRecommendations(ctx context.Context, viewerAccountID string, policy RuntimePolicy) ([]api.RecommendedPerson, error) {
	col, err := s.followingsCol()
	if err != nil {
		return nil, err
	}

	blockedSet, err := s.loadViewerBlockedAuthors(ctx, viewerAccountID)
	if err != nil {
		return nil, err
	}

	// 1. Load all viewer followings (normal, special, whisper) so we exclude already-followed accounts,
	// and select bounded non-whisper seeds (prioritizing special follows, then most recent).
	readLimit := int64(max(policy.MaxFollowing, DefaultMaxFollowing))
	var viewerRows []struct {
		FollowingUUID string `store:"followingUuid"`
		RelationType  string `store:"relationType"`
		FollowingType string `store:"followingType"`
	}
	if err := col.Find(
		ctx,
		datastore.Eq("followerUuid", viewerAccountID),
		datastore.FindOptions{
			Projection: []string{"followingUuid", "relationType", "followingType", "followingCreateTime"},
			Sort:       []datastore.SortField{datastore.Desc("followingCreateTime"), datastore.Desc("_id")},
			Limit:      readLimit,
		},
		&viewerRows,
	); err != nil {
		return nil, err
	}
	excluded := make(map[string]bool, 64)
	excluded[viewerAccountID] = true
	for id := range blockedSet {
		excluded[id] = true
	}
	specialSeedsList := make([]string, 0)
	normalSeedsList := make([]string, 0)
	specialSeedSet := make(map[string]bool)
	for _, row := range viewerRows {
		id := row.FollowingUUID
		if id == "" || id == viewerAccountID {
			continue
		}
		excluded[id] = true
		if blockedSet[id] {
			continue
		}
		rel := NormalizeRelationType(row.RelationType, row.FollowingType)
		switch rel {
		case api.RelationSpecial:
			specialSeedsList = append(specialSeedsList, id)
			specialSeedSet[id] = true
		case api.RelationNormal:
			normalSeedsList = append(normalSeedsList, id)
		}
	}

	seeds := make([]string, 0, min(len(specialSeedsList)+len(normalSeedsList), peerRecMaxSeeds))
	for _, id := range specialSeedsList {
		if len(seeds) >= peerRecMaxSeeds {
			break
		}
		seeds = append(seeds, id)
	}
	for _, id := range normalSeedsList {
		if len(seeds) >= peerRecMaxSeeds {
			break
		}
		seeds = append(seeds, id)
	}
	if len(seeds) == 0 {
		return []api.RecommendedPerson{}, nil
	}

	// 2. Identify which seeds are mutual friends with viewer (public reverse edge exists).
	mutualSeedSet := make(map[string]bool)
	var revRows []struct {
		FollowerUUID string `store:"followerUuid"`
	}
	if err := col.Find(
		ctx,
		publicEdgeFilter(datastore.And(
			datastore.In("followerUuid", seeds),
			datastore.Eq("followingUuid", viewerAccountID),
		)),
		datastore.FindOptions{Projection: []string{"followerUuid"}},
		&revRows,
	); err != nil {
		return nil, err
	}
	for _, row := range revRows {
		if row.FollowerUUID != "" {
			mutualSeedSet[row.FollowerUUID] = true
		}
	}

	// 3. Hop 2 aggregation: ONLY traverse public (non-whisper) outgoing edges of seeds!
	// Whisper edges of seeds are strictly excluded so secret whisper follows never leak.
	excludedList := make([]string, 0, len(excluded))
	for id := range excluded {
		excludedList = append(excludedList, id)
	}
	var grouped []struct {
		AccountID     string `store:"followingUuid"`
		CoFollowCount int64  `store:"coFollowCount"`
	}
	if err := col.AggregateGroup(ctx, datastore.GroupQuery{
		Match: publicEdgeFilter(datastore.And(
			datastore.In("followerUuid", seeds),
			datastore.Nin("followingUuid", excludedList),
		)),
		GroupBy: []string{"followingUuid"},
		Metrics: []datastore.GroupMetric{{As: "coFollowCount", Func: datastore.AggCount}},
		Sort:    []datastore.SortField{datastore.Desc("coFollowCount"), datastore.Asc("followingUuid")},
		Limit:   int64(peerRecRawCandidateCap),
	}, &grouped); err != nil {
		return nil, err
	}
	if len(grouped) == 0 {
		return []api.RecommendedPerson{}, nil
	}

	topIDs := make([]string, 0, len(grouped))
	for _, g := range grouped {
		if g.AccountID == "" || excluded[g.AccountID] {
			continue
		}
		topIDs = append(topIDs, g.AccountID)
	}
	if len(topIDs) == 0 {
		return []api.RecommendedPerson{}, nil
	}

	// Fetch exact seed contributors for the bounded top candidates (<= peerRecRawCandidateCap).
	var edgeRows []struct {
		FollowerUUID  string `store:"followerUuid"`
		FollowingUUID string `store:"followingUuid"`
	}
	if err := col.Find(
		ctx,
		publicEdgeFilter(datastore.And(
			datastore.In("followerUuid", seeds),
			datastore.In("followingUuid", topIDs),
		)),
		datastore.FindOptions{Projection: []string{"followerUuid", "followingUuid"}},
		&edgeRows,
	); err != nil {
		return nil, err
	}
	seedsByCandidate := make(map[string][]string, len(topIDs))
	seenPair := make(map[string]map[string]struct{}, len(topIDs))
	for _, e := range edgeRows {
		if e.FollowerUUID == "" || e.FollowingUUID == "" {
			continue
		}
		set := seenPair[e.FollowingUUID]
		if set == nil {
			set = make(map[string]struct{})
			seenPair[e.FollowingUUID] = set
		}
		if _, dup := set[e.FollowerUUID]; dup {
			continue
		}
		set[e.FollowerUUID] = struct{}{}
		seedsByCandidate[e.FollowingUUID] = append(seedsByCandidate[e.FollowingUUID], e.FollowerUUID)
	}

	rawCandidates := make([]PeerCandidateRaw, 0, len(topIDs))
	for _, id := range topIDs {
		seedList := seedsByCandidate[id]
		if len(seedList) == 0 {
			continue
		}
		rawCandidates = append(rawCandidates, PeerCandidateRaw{
			AccountID: id,
			SeedIDs:   seedList,
		})
	}
	if len(rawCandidates) == 0 {
		return []api.RecommendedPerson{}, nil
	}

	// 4. Score and rank candidates deterministically; keep extra headroom for bidirectional block filtering.
	ranked := RankPeerCandidates(len(seeds), mutualSeedSet, specialSeedSet, rawCandidates, peerRecRawCandidateCap)
	selected := make([]ScoredPeerCandidate, 0, min(len(ranked), MaxPeerRecommendCandidates))
	for _, cand := range ranked {
		if len(selected) >= MaxPeerRecommendCandidates {
			break
		}
		if s.Blocking != nil {
			blocked, byOther, hidden, bErr := s.Blocking.BlockRelations(ctx, viewerAccountID, cand.AccountID, 0)
			if bErr != nil {
				return nil, bErr
			}
			if blocked || byOther || hidden {
				continue
			}
		}
		selected = append(selected, cand)
	}
	if len(selected) == 0 {
		return []api.RecommendedPerson{}, nil
	}

	// 5. Batch-hydrate profile cards & viewer aliases for both candidates and sample mutual/seed followers.
	hydrateIDSet := make(map[string]struct{}, len(selected)*2)
	hydrateIDs := make([]string, 0, len(selected)*2)
	addID := func(id string) {
		if id == "" {
			return
		}
		if _, ok := hydrateIDSet[id]; ok {
			return
		}
		hydrateIDSet[id] = struct{}{}
		hydrateIDs = append(hydrateIDs, id)
	}
	for _, cand := range selected {
		addID(cand.AccountID)
		for _, sid := range cand.SampleSeedIDs {
			addID(sid)
		}
	}

	var profiles map[string]ProfileCard
	if s.Profiles != nil && len(hydrateIDs) > 0 {
		if cards, pErr := s.Profiles.BatchByAccountIDs(ctx, hydrateIDs); pErr == nil {
			profiles = cards
		}
	}
	var accounts map[string]AccountSummary
	if s.Accounts != nil && len(hydrateIDs) > 0 {
		if accs, aErr := s.Accounts.BatchByAccountIDs(ctx, hydrateIDs); aErr == nil {
			accounts = accs
		}
	}
	aliases, _ := s.BatchAliases(ctx, viewerAccountID, hydrateIDs)

	out := make([]api.RecommendedPerson, 0, len(selected))
	for _, cand := range selected {
		rec := api.RecommendedPerson{
			AccountID:     cand.AccountID,
			Score:         cand.Score,
			CoFollowCount: cand.CoFollowCount,
			MutualCount:   cand.MutualCount,
		}
		if c, ok := profiles[cand.AccountID]; ok {
			rec.UID = c.UID
			rec.Username = c.Username
			rec.Nickname = c.Nickname
			rec.Avatar = c.Avatar
			rec.Signature = c.Signature
		}
		if rec.UID == 0 {
			if acc, ok := accounts[cand.AccountID]; ok {
				rec.UID = acc.UID
			}
		}
		if len(cand.SampleSeedIDs) > 0 {
			samples := make([]api.RelationUser, 0, len(cand.SampleSeedIDs))
			for _, sid := range cand.SampleSeedIDs {
				su := api.RelationUser{
					AccountID: sid,
					IsMutual:  mutualSeedSet[sid],
					Alias:     aliases[sid],
				}
				if c, ok := profiles[sid]; ok {
					su.UID = c.UID
					su.Username = c.Username
					su.Nickname = c.Nickname
					su.Avatar = c.Avatar
					su.Signature = c.Signature
				}
				if su.UID == 0 {
					if acc, ok := accounts[sid]; ok {
						su.UID = acc.UID
					}
				}
				samples = append(samples, su)
			}
			rec.SampleFollowers = samples
		}
		out = append(out, rec)
	}
	return out, nil
}

func (s *Store) loadViewerBlockedAuthors(ctx context.Context, viewerAccountID string) (map[string]bool, error) {
	blocked := make(map[string]bool)
	if s.ContentPolicy == nil || viewerAccountID == "" {
		return blocked, nil
	}
	rules, err := s.ContentPolicy.ForAccount(ctx, viewerAccountID)
	if err != nil {
		return nil, err
	}
	for _, author := range rules.Authors {
		if author != nil && *author != "" {
			blocked[*author] = true
		}
	}
	return blocked, nil
}

func (s *Store) hydrateRelationUsers(ctx context.Context, viewerAccountID string, out []api.RelationUser, ids []string) {
	if len(ids) == 0 {
		return
	}
	if s.Profiles != nil {
		if cards, pErr := s.Profiles.BatchByAccountIDs(ctx, ids); pErr == nil {
			for i := range out {
				if c, ok := cards[out[i].AccountID]; ok {
					out[i].UID = c.UID
					out[i].Username = c.Username
					out[i].Nickname = c.Nickname
					out[i].Avatar = c.Avatar
					out[i].Signature = c.Signature
				}
			}
		}
	}
	if s.Accounts != nil {
		var missing []string
		for _, u := range out {
			if u.UID == 0 {
				missing = append(missing, u.AccountID)
			}
		}
		if len(missing) > 0 {
			if accs, aErr := s.Accounts.BatchByAccountIDs(ctx, missing); aErr == nil {
				for i := range out {
					if out[i].UID == 0 {
						if acc, ok := accs[out[i].AccountID]; ok {
							out[i].UID = acc.UID
						}
					}
				}
			}
		}
	}
	if viewerAccountID != "" {
		if aliases, aErr := s.BatchAliases(ctx, viewerAccountID, ids); aErr == nil && len(aliases) > 0 {
			for i := range out {
				if alias, ok := aliases[out[i].AccountID]; ok {
					out[i].Alias = alias
				}
			}
		}
	}
}
