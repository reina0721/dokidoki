package engine

import (
	"context"
	"net/url"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

const (
	DefaultIndexName = "dokidoki_unified_v1"

	AnalyzerStandard = "standard"
	AnalyzerICU      = "icu_analyzer"
	AnalyzerIK       = "ik_max_word"
)

type Settings struct {
	Endpoints []string
	IndexName string
	Username  string
	Password  string
	Analyzer  string
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}

	rawEndpoints, _ := s.Lookup("SEARCH_INDEX_ENDPOINTS")
	var endpoints []string
	for part := range strings.SplitSeq(rawEndpoints, ",") {
		ep := strings.TrimSpace(part)
		if ep == "" {
			continue
		}
		ep = strings.TrimRight(ep, "/")
		if !validEndpointURL(ep) {
			return Settings{}, configport.InvalidField(s, "SEARCH_INDEX_ENDPOINTS")
		}
		endpoints = append(endpoints, ep)
	}

	indexName, _ := s.Lookup("SEARCH_INDEX_NAME")
	indexName = strings.TrimSpace(indexName)
	if indexName == "" {
		indexName = DefaultIndexName
	} else if !validIndexName(indexName) {
		return Settings{}, configport.InvalidField(s, "SEARCH_INDEX_NAME")
	}

	username, _ := s.Lookup("SEARCH_INDEX_USERNAME")
	password, _ := s.Lookup("SEARCH_INDEX_PASSWORD")

	rawAnalyzer, _ := s.Lookup("SEARCH_INDEX_ANALYZER")
	analyzer := strings.ToLower(strings.TrimSpace(rawAnalyzer))
	if analyzer == "" {
		analyzer = AnalyzerStandard
	}
	switch analyzer {
	case AnalyzerStandard, AnalyzerICU, AnalyzerIK:
	default:
		return Settings{}, configport.InvalidField(s, "SEARCH_INDEX_ANALYZER")
	}

	return Settings{
		Endpoints: endpoints,
		IndexName: indexName,
		Username:  strings.TrimSpace(username),
		Password:  strings.TrimSpace(password),
		Analyzer:  analyzer,
	}, ctx.Err()
}

func validEndpointURL(raw string) bool {
	if strings.ContainsAny(raw, " \\\r\n\t#") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func validIndexName(name string) bool {
	if len(name) == 0 || len(name) > 128 || name[0] == '.' || name[0] == '-' || name[0] == '_' {
		return false
	}
	for _, r := range name {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-') {
			return false
		}
	}
	return true
}
