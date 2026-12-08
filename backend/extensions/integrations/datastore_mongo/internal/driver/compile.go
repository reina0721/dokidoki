package driver

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func validateFieldPath(path string) error {
	if err := datastore.ValidateFieldPath(path); err != nil {
		return err
	}
	if strings.HasPrefix(path, "$") {
		return fmt.Errorf("%w: field path %q must not start with '$'", datastore.ErrInvalidQuery, path)
	}
	return nil
}

// CompileFilter translates an engine-neutral datastore.Filter into a native MongoDB bson.D predicate.
func CompileFilter(f datastore.Filter) (bson.D, error) {
	if f.IsEmpty() {
		return bson.D{}, nil
	}
	switch f.Op {
	case datastore.OpAnd:
		parts := make(bson.A, 0, len(f.Children))
		for _, child := range f.Children {
			if child.IsEmpty() {
				continue
			}
			compiled, err := CompileFilter(child)
			if err != nil {
				return nil, err
			}
			if len(compiled) > 0 {
				parts = append(parts, compiled)
			}
		}
		if len(parts) == 0 {
			return bson.D{}, nil
		}
		if len(parts) == 1 {
			return parts[0].(bson.D), nil
		}
		return bson.D{{Key: "$and", Value: parts}}, nil

	case datastore.OpOr:
		parts := make(bson.A, 0, len(f.Children))
		for _, child := range f.Children {
			if child.IsEmpty() {
				continue
			}
			compiled, err := CompileFilter(child)
			if err != nil {
				return nil, err
			}
			if len(compiled) > 0 {
				parts = append(parts, compiled)
			}
		}
		if len(parts) == 0 {
			return bson.D{}, nil
		}
		if len(parts) == 1 {
			return parts[0].(bson.D), nil
		}
		return bson.D{{Key: "$or", Value: parts}}, nil

	case datastore.OpNot:
		if f.Sub == nil {
			return bson.D{}, nil
		}
		sub, err := CompileFilter(*f.Sub)
		if err != nil {
			return nil, err
		}
		return bson.D{{Key: "$nor", Value: bson.A{sub}}}, nil

	case datastore.OpEq, datastore.OpNe, datastore.OpGt, datastore.OpGte, datastore.OpLt, datastore.OpLte:
		if err := validateFieldPath(f.Field); err != nil {
			return nil, err
		}
		op, err := mongoCmpOp(f.Op)
		if err != nil {
			return nil, err
		}
		val, err := GoValToBSON(f.Value)
		if err != nil {
			return nil, err
		}
		return bson.D{{Key: f.Field, Value: bson.D{{Key: op, Value: val}}}}, nil

	case datastore.OpIn, datastore.OpNin:
		if err := validateFieldPath(f.Field); err != nil {
			return nil, err
		}
		arr := make(bson.A, len(f.Values))
		for i, v := range f.Values {
			bv, err := GoValToBSON(v)
			if err != nil {
				return nil, err
			}
			arr[i] = bv
		}
		op := "$in"
		if f.Op == datastore.OpNin {
			op = "$nin"
		}
		return bson.D{{Key: f.Field, Value: bson.D{{Key: op, Value: arr}}}}, nil

	case datastore.OpExists:
		if err := validateFieldPath(f.Field); err != nil {
			return nil, err
		}
		want, ok := f.Value.(bool)
		if !ok {
			return nil, fmt.Errorf("%w: exists filter requires bool value, got %T", datastore.ErrInvalidQuery, f.Value)
		}
		return bson.D{{Key: f.Field, Value: bson.D{{Key: "$exists", Value: want}}}}, nil

	case datastore.OpContains:
		if err := validateFieldPath(f.Field); err != nil {
			return nil, err
		}
		needle := fmt.Sprint(f.Value)
		return compileRegexField(f.Field, regexp.QuoteMeta(needle), f.CaseInsensitive), nil

	case datastore.OpPrefix:
		if err := validateFieldPath(f.Field); err != nil {
			return nil, err
		}
		prefix := fmt.Sprint(f.Value)
		return compileRegexField(f.Field, "^"+regexp.QuoteMeta(prefix), f.CaseInsensitive), nil

	case datastore.OpRegex:
		if err := validateFieldPath(f.Field); err != nil {
			return nil, err
		}
		pattern := fmt.Sprint(f.Value)
		return compileRegexField(f.Field, pattern, f.CaseInsensitive), nil

	case datastore.OpElemMatch:
		if err := validateFieldPath(f.Field); err != nil {
			return nil, err
		}
		if f.Sub == nil {
			return nil, fmt.Errorf("%w: elem_match missing sub-filter", datastore.ErrInvalidQuery)
		}
		sub, err := compileElemFilter(*f.Sub)
		if err != nil {
			return nil, err
		}
		return bson.D{{Key: f.Field, Value: bson.D{{Key: "$elemMatch", Value: sub}}}}, nil

	case datastore.OpFieldCmp:
		if err := validateFieldPath(f.Field); err != nil {
			return nil, err
		}
		if err := validateFieldPath(f.RightField); err != nil {
			return nil, err
		}
		op, err := mongoCmpOp(f.SubOp)
		if err != nil {
			return nil, err
		}
		out := bson.D{{Key: f.Field, Value: bson.D{{Key: "$exists", Value: true}}}}
		if f.RightField != f.Field {
			out = append(out, bson.E{Key: f.RightField, Value: bson.D{{Key: "$exists", Value: true}}})
		}
		out = append(out, bson.E{
			Key:   "$expr",
			Value: bson.D{{Key: op, Value: bson.A{"$" + f.Field, "$" + f.RightField}}},
		})
		return out, nil

	default:
		return nil, fmt.Errorf("%w: unsupported filter operator %q", datastore.ErrInvalidQuery, f.Op)
	}
}

func compileRegexField(field, pattern string, caseInsensitive bool) bson.D {
	expr := bson.D{{Key: "$regex", Value: pattern}}
	if caseInsensitive {
		expr = append(expr, bson.E{Key: "$options", Value: "i"})
	}
	return bson.D{{Key: field, Value: expr}}
}

// compileElemFilter compiles predicates inside $elemMatch or $pull, supporting both
// document element filters (non-empty Field) and scalar element filters (empty Field).
func compileElemFilter(f datastore.Filter) (bson.D, error) {
	if f.IsEmpty() {
		return bson.D{}, nil
	}
	if isScalarElemFilter(f) {
		return compileScalarElemFilter(f)
	}
	return CompileFilter(f)
}

func isScalarElemFilter(f datastore.Filter) bool {
	switch f.Op {
	case datastore.OpAnd:
		if len(f.Children) == 0 {
			return false
		}
		for _, child := range f.Children {
			if !isScalarElemFilter(child) {
				return false
			}
		}
		return true
	case datastore.OpEq, datastore.OpNe, datastore.OpGt, datastore.OpGte, datastore.OpLt, datastore.OpLte,
		datastore.OpIn, datastore.OpNin, datastore.OpContains, datastore.OpPrefix, datastore.OpRegex:
		return f.Field == ""
	default:
		return false
	}
}

func compileScalarElemFilter(f datastore.Filter) (bson.D, error) {
	switch f.Op {
	case datastore.OpAnd:
		out := bson.D{}
		for _, child := range f.Children {
			part, err := compileScalarElemFilter(child)
			if err != nil {
				return nil, err
			}
			out = append(out, part...)
		}
		return out, nil
	case datastore.OpEq, datastore.OpNe, datastore.OpGt, datastore.OpGte, datastore.OpLt, datastore.OpLte:
		op, err := mongoCmpOp(f.Op)
		if err != nil {
			return nil, err
		}
		val, err := GoValToBSON(f.Value)
		if err != nil {
			return nil, err
		}
		return bson.D{{Key: op, Value: val}}, nil
	case datastore.OpIn, datastore.OpNin:
		arr := make(bson.A, len(f.Values))
		for i, v := range f.Values {
			bv, err := GoValToBSON(v)
			if err != nil {
				return nil, err
			}
			arr[i] = bv
		}
		op := "$in"
		if f.Op == datastore.OpNin {
			op = "$nin"
		}
		return bson.D{{Key: op, Value: arr}}, nil
	case datastore.OpContains:
		return compileRegexOps(regexp.QuoteMeta(fmt.Sprint(f.Value)), f.CaseInsensitive), nil
	case datastore.OpPrefix:
		return compileRegexOps("^"+regexp.QuoteMeta(fmt.Sprint(f.Value)), f.CaseInsensitive), nil
	case datastore.OpRegex:
		return compileRegexOps(fmt.Sprint(f.Value), f.CaseInsensitive), nil
	default:
		return nil, fmt.Errorf("%w: unsupported scalar element operator %q", datastore.ErrInvalidQuery, f.Op)
	}
}

func compileRegexOps(pattern string, caseInsensitive bool) bson.D {
	out := bson.D{{Key: "$regex", Value: pattern}}
	if caseInsensitive {
		out = append(out, bson.E{Key: "$options", Value: "i"})
	}
	return out
}

func mongoCmpOp(op datastore.CmpOp) (string, error) {
	switch op {
	case datastore.OpEq:
		return "$eq", nil
	case datastore.OpNe:
		return "$ne", nil
	case datastore.OpGt:
		return "$gt", nil
	case datastore.OpGte:
		return "$gte", nil
	case datastore.OpLt:
		return "$lt", nil
	case datastore.OpLte:
		return "$lte", nil
	default:
		return "", fmt.Errorf("%w: unsupported comparison operator %q", datastore.ErrInvalidQuery, op)
	}
}

// CompilePartialFilter compiles a Filter for MongoDB partialFilterExpression indexes,
// flattening non-overlapping top-level $and clauses into a single document.
func CompilePartialFilter(f datastore.Filter) (bson.D, error) {
	if f.IsEmpty() {
		return nil, nil
	}
	if f.Op == datastore.OpAnd {
		flat := bson.D{}
		seen := map[string]bool{}
		collision := false
		for _, child := range f.Children {
			if child.IsEmpty() {
				continue
			}
			part, err := CompilePartialFilter(child)
			if err != nil {
				return nil, err
			}
			for _, elem := range part {
				if seen[elem.Key] {
					collision = true
					break
				}
				seen[elem.Key] = true
				flat = append(flat, elem)
			}
			if collision {
				break
			}
		}
		if !collision {
			return flat, nil
		}
	}
	return CompileFilter(f)
}

// CompileMutation translates a datastore.Mutation into a native MongoDB update bson.D.
func CompileMutation(m datastore.Mutation) (bson.D, error) {
	if m.IsEmpty() {
		return nil, fmt.Errorf("%w: empty mutation", datastore.ErrInvalidQuery)
	}
	var (
		setDoc         bson.D
		setOnInsertDoc bson.D
		unsetDoc       bson.D
		incDoc         bson.D
		maxDoc         bson.D
		minDoc         bson.D
		pushDoc        bson.D
		addToSetDoc    bson.D
		pullDoc        bson.D
	)

	for _, step := range m.Steps {
		if err := validateFieldPath(step.Field); err != nil {
			return nil, err
		}
		switch step.Op {
		case datastore.MutSet:
			val, err := GoValToBSON(step.Value)
			if err != nil {
				return nil, err
			}
			setDoc = upsertElem(setDoc, step.Field, val)

		case datastore.MutSetOnInsert:
			val, err := GoValToBSON(step.Value)
			if err != nil {
				return nil, err
			}
			setOnInsertDoc = upsertElem(setOnInsertDoc, step.Field, val)

		case datastore.MutUnset:
			unsetDoc = upsertElem(unsetDoc, step.Field, "")

		case datastore.MutInc:
			val, err := GoValToBSON(step.Value)
			if err != nil {
				return nil, err
			}
			incDoc = upsertElem(incDoc, step.Field, val)

		case datastore.MutMax:
			val, err := GoValToBSON(step.Value)
			if err != nil {
				return nil, err
			}
			maxDoc = upsertElem(maxDoc, step.Field, val)

		case datastore.MutMin:
			val, err := GoValToBSON(step.Value)
			if err != nil {
				return nil, err
			}
			minDoc = upsertElem(minDoc, step.Field, val)

		case datastore.MutPush:
			vals, err := toBSONArray(step.Values)
			if err != nil {
				return nil, err
			}
			pushDoc = mergePushElem(pushDoc, step.Field, vals, step.SliceLimit)

		case datastore.MutAddToSet:
			vals, err := toBSONArray(step.Values)
			if err != nil {
				return nil, err
			}
			addToSetDoc = mergeAddToSetElem(addToSetDoc, step.Field, vals)

		case datastore.MutPull:
			val, err := GoValToBSON(step.Value)
			if err != nil {
				return nil, err
			}
			pullDoc = upsertElem(pullDoc, step.Field, val)

		case datastore.MutPullFilter:
			if step.SubFilter == nil {
				return nil, fmt.Errorf("%w: pull_filter missing sub-filter", datastore.ErrInvalidQuery)
			}
			sub, err := compileElemFilter(*step.SubFilter)
			if err != nil {
				return nil, err
			}
			pullDoc = upsertElem(pullDoc, step.Field, sub)

		default:
			return nil, fmt.Errorf("%w: unsupported mutation operator %q", datastore.ErrInvalidQuery, step.Op)
		}
	}

	out := bson.D{}
	appendIf := func(op string, body bson.D) {
		if len(body) > 0 {
			out = append(out, bson.E{Key: op, Value: body})
		}
	}
	appendIf("$set", setDoc)
	appendIf("$setOnInsert", setOnInsertDoc)
	appendIf("$unset", unsetDoc)
	appendIf("$inc", incDoc)
	appendIf("$max", maxDoc)
	appendIf("$min", minDoc)
	appendIf("$push", pushDoc)
	appendIf("$addToSet", addToSetDoc)
	appendIf("$pull", pullDoc)
	return out, nil
}

func compileMutationForUpsert(filter datastore.Filter, m datastore.Mutation, upsert bool) (bson.D, error) {
	u, err := CompileMutation(m)
	if err != nil {
		return nil, err
	}
	if !upsert || filterTouchesID(filter) || mutationTouchesID(m) {
		return u, nil
	}
	newID := datastore.NewID()
	for i := range u {
		if u[i].Key == "$setOnInsert" {
			existing := u[i].Value.(bson.D)
			u[i].Value = upsertElem(existing, "_id", newID)
			return u, nil
		}
	}
	return append(u, bson.E{Key: "$setOnInsert", Value: bson.D{{Key: "_id", Value: newID}}}), nil
}

func filterTouchesID(f datastore.Filter) bool {
	switch f.Op {
	case datastore.OpEq:
		return f.Field == "_id"
	case datastore.OpAnd:
		for _, c := range f.Children {
			if filterTouchesID(c) {
				return true
			}
		}
	}
	return false
}

func mutationTouchesID(m datastore.Mutation) bool {
	for _, s := range m.Steps {
		if s.Field == "_id" {
			return true
		}
	}
	return false
}

func upsertElem(d bson.D, key string, val any) bson.D {
	for i := range d {
		if d[i].Key == key {
			d[i].Value = val
			return d
		}
	}
	return append(d, bson.E{Key: key, Value: val})
}

func toBSONArray(vals []any) (bson.A, error) {
	arr := make(bson.A, len(vals))
	for i, v := range vals {
		bv, err := GoValToBSON(v)
		if err != nil {
			return nil, err
		}
		arr[i] = bv
	}
	return arr, nil
}

func mergePushElem(d bson.D, field string, vals bson.A, sliceLimit int) bson.D {
	for i := range d {
		if d[i].Key == field {
			spec := d[i].Value.(bson.D)
			var combined bson.A
			for _, e := range spec {
				if e.Key == "$each" {
					combined = append(combined, e.Value.(bson.A)...)
				}
			}
			combined = append(combined, vals...)
			next := bson.D{{Key: "$each", Value: combined}}
			if sliceLimit != 0 {
				next = append(next, bson.E{Key: "$slice", Value: int32(sliceLimit)})
			}
			d[i].Value = next
			return d
		}
	}
	spec := bson.D{{Key: "$each", Value: vals}}
	if sliceLimit != 0 {
		spec = append(spec, bson.E{Key: "$slice", Value: int32(sliceLimit)})
	}
	return append(d, bson.E{Key: field, Value: spec})
}

func mergeAddToSetElem(d bson.D, field string, vals bson.A) bson.D {
	for i := range d {
		if d[i].Key == field {
			spec := d[i].Value.(bson.D)
			var combined bson.A
			for _, e := range spec {
				if e.Key == "$each" {
					combined = append(combined, e.Value.(bson.A)...)
				}
			}
			combined = append(combined, vals...)
			d[i].Value = bson.D{{Key: "$each", Value: combined}}
			return d
		}
	}
	return append(d, bson.E{Key: field, Value: bson.D{{Key: "$each", Value: vals}}})
}

// CompileSort converts datastore.SortField entries into a MongoDB sort bson.D.
func CompileSort(fields []datastore.SortField) (bson.D, error) {
	if len(fields) == 0 {
		return nil, nil
	}
	out := make(bson.D, 0, len(fields))
	for _, sf := range fields {
		if err := validateFieldPath(sf.Field); err != nil {
			return nil, err
		}
		dir := int32(1)
		if sf.Desc {
			dir = -1
		}
		out = upsertElem(out, sf.Field, dir)
	}
	return out, nil
}

// CompileProjection builds an inclusive MongoDB projection document.
func CompileProjection(fields []string) (bson.D, error) {
	if len(fields) == 0 {
		return nil, nil
	}
	out := make(bson.D, 0, len(fields))
	for _, field := range fields {
		if err := validateFieldPath(field); err != nil {
			return nil, err
		}
		out = upsertElem(out, field, int32(1))
	}
	return out, nil
}

// CompileGroupPipeline translates a datastore.GroupQuery into a MongoDB aggregation pipeline.
func CompileGroupPipeline(req datastore.GroupQuery) (bson.A, error) {
	pipeline := bson.A{}

	if !req.Match.IsEmpty() {
		matchDoc, err := CompileFilter(req.Match)
		if err != nil {
			return nil, err
		}
		if len(matchDoc) > 0 {
			pipeline = append(pipeline, bson.D{{Key: "$match", Value: matchDoc}})
		}
	}

	if req.UnwindPath != "" {
		if err := validateFieldPath(req.UnwindPath); err != nil {
			return nil, err
		}
		pipeline = append(pipeline, bson.D{{Key: "$unwind", Value: "$" + req.UnwindPath}})
	}

	if !req.PostMatch.IsEmpty() {
		postMatchDoc, err := CompileFilter(req.PostMatch)
		if err != nil {
			return nil, err
		}
		if len(postMatchDoc) > 0 {
			pipeline = append(pipeline, bson.D{{Key: "$match", Value: postMatchDoc}})
		}
	}

	var groupID any
	switch len(req.GroupBy) {
	case 0:
		groupID = nil
	case 1:
		if err := validateFieldPath(req.GroupBy[0]); err != nil {
			return nil, err
		}
		groupID = "$" + req.GroupBy[0]
	default:
		idDoc := make(bson.D, 0, len(req.GroupBy))
		for i, gf := range req.GroupBy {
			if err := validateFieldPath(gf); err != nil {
				return nil, err
			}
			idDoc = append(idDoc, bson.E{Key: "k" + strconv.Itoa(i), Value: "$" + gf})
		}
		groupID = idDoc
	}

	groupStage := bson.D{{Key: "_id", Value: groupID}}
	avgFields := make([]string, 0)
	for _, m := range req.Metrics {
		if err := validateFieldPath(m.As); err != nil {
			return nil, err
		}
		switch m.Func {
		case datastore.AggCount:
			groupStage = append(groupStage, bson.E{Key: m.As, Value: bson.D{{Key: "$sum", Value: int64(1)}}})
		case datastore.AggSum:
			if err := validateFieldPath(m.Field); err != nil {
				return nil, err
			}
			groupStage = append(groupStage, bson.E{Key: m.As, Value: bson.D{{Key: "$sum", Value: "$" + m.Field}}})
		case datastore.AggMin:
			if err := validateFieldPath(m.Field); err != nil {
				return nil, err
			}
			groupStage = append(groupStage, bson.E{Key: m.As, Value: bson.D{{Key: "$min", Value: "$" + m.Field}}})
		case datastore.AggMax:
			if err := validateFieldPath(m.Field); err != nil {
				return nil, err
			}
			groupStage = append(groupStage, bson.E{Key: m.As, Value: bson.D{{Key: "$max", Value: "$" + m.Field}}})
		case datastore.AggAvg:
			if err := validateFieldPath(m.Field); err != nil {
				return nil, err
			}
			groupStage = append(groupStage, bson.E{Key: m.As, Value: bson.D{{Key: "$avg", Value: "$" + m.Field}}})
			avgFields = append(avgFields, m.As)
		default:
			return nil, fmt.Errorf("%w: unsupported aggregate function %q", datastore.ErrInvalidQuery, m.Func)
		}
	}
	pipeline = append(pipeline, bson.D{{Key: "$group", Value: groupStage}})

	// Project GroupBy keys back onto canonical field paths and normalize empty $avg to 0.
	setFields := bson.D{}
	unsetID := false
	switch len(req.GroupBy) {
	case 0:
		unsetID = true
	case 1:
		if req.GroupBy[0] != "_id" {
			setFields = append(setFields, bson.E{Key: req.GroupBy[0], Value: "$_id"})
		}
	default:
		hasIDKey := false
		for i, gf := range req.GroupBy {
			if gf == "_id" {
				hasIDKey = true
			}
			setFields = append(setFields, bson.E{Key: gf, Value: "$_id.k" + strconv.Itoa(i)})
		}
		unsetID = !hasIDKey
	}
	for _, f := range avgFields {
		setFields = append(setFields, bson.E{Key: f, Value: bson.D{{Key: "$ifNull", Value: bson.A{"$" + f, float64(0)}}}})
	}
	if len(setFields) > 0 {
		pipeline = append(pipeline, bson.D{{Key: "$set", Value: setFields}})
	}
	if unsetID {
		pipeline = append(pipeline, bson.D{{Key: "$unset", Value: "_id"}})
	}

	if !req.Having.IsEmpty() {
		havingDoc, err := CompileFilter(req.Having)
		if err != nil {
			return nil, err
		}
		if len(havingDoc) > 0 {
			pipeline = append(pipeline, bson.D{{Key: "$match", Value: havingDoc}})
		}
	}

	if len(req.Sort) > 0 {
		sortDoc, err := CompileSort(req.Sort)
		if err != nil {
			return nil, err
		}
		pipeline = append(pipeline, bson.D{{Key: "$sort", Value: sortDoc}})
	}

	if req.Skip > 0 {
		pipeline = append(pipeline, bson.D{{Key: "$skip", Value: req.Skip}})
	}
	if req.Limit > 0 {
		pipeline = append(pipeline, bson.D{{Key: "$limit", Value: req.Limit}})
	}

	return pipeline, nil
}

type compiledIndex struct {
	model              mongo.IndexModel
	name               string
	keys               bson.D
	unique             bool
	partial            bson.D
	expireAfterSeconds *int32
}

// CompileIndexModel translates a datastore.IndexSpec into a native mongo.IndexModel.
func CompileIndexModel(spec datastore.IndexSpec) (mongo.IndexModel, error) {
	ci, err := compileIndex(spec, false)
	if err != nil {
		return mongo.IndexModel{}, err
	}
	return ci.model, nil
}

func compileIndex(spec datastore.IndexSpec, forceZeroTTL bool) (compiledIndex, error) {
	if len(spec.Keys) == 0 {
		return compiledIndex{}, fmt.Errorf("%w: index %q requires at least one key", datastore.ErrInvalidQuery, spec.Name)
	}
	keys := make(bson.D, 0, len(spec.Keys))
	for _, k := range spec.Keys {
		if err := validateFieldPath(k.Field); err != nil {
			return compiledIndex{}, err
		}
		var dir int32
		switch k.Direction {
		case 0, datastore.KeyAsc, datastore.KeyMultikey:
			dir = 1
		case datastore.KeyDesc:
			dir = -1
		default:
			return compiledIndex{}, fmt.Errorf("%w: unsupported index key direction %d", datastore.ErrInvalidQuery, k.Direction)
		}
		keys = append(keys, bson.E{Key: k.Field, Value: dir})
	}

	opts := options.Index()
	if spec.Name != "" {
		opts.SetName(spec.Name)
	}
	if spec.Unique {
		opts.SetUnique(true)
	}

	var partial bson.D
	if !spec.PartialFilter.IsEmpty() {
		var err error
		partial, err = CompilePartialFilter(spec.PartialFilter)
		if err != nil {
			return compiledIndex{}, err
		}
		if len(partial) > 0 {
			opts.SetPartialFilterExpression(partial)
		}
	}

	var ttl *int32
	if spec.ExpireAfter > 0 {
		secs := spec.ExpireAfter / time.Second
		if secs == 0 {
			secs = 1
		}
		if secs > math.MaxInt32 {
			return compiledIndex{}, fmt.Errorf("%w: expireAfter %s exceeds int32 seconds", datastore.ErrInvalidQuery, spec.ExpireAfter)
		}
		v := int32(secs)
		ttl = &v
		opts.SetExpireAfterSeconds(v)
	} else if forceZeroTTL {
		v := int32(0)
		ttl = &v
		opts.SetExpireAfterSeconds(v)
	}

	return compiledIndex{
		model: mongo.IndexModel{
			Keys:    keys,
			Options: opts,
		},
		name:               spec.Name,
		keys:               keys,
		unique:             spec.Unique,
		partial:            partial,
		expireAfterSeconds: ttl,
	}, nil
}
