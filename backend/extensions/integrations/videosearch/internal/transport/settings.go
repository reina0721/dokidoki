package transport

import (
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"strings"
)

type Settings struct{ Hosts, User, Password, Index string }
type Access struct {
	Read, Write Settings
	Split       bool
}

func hosts(s configport.Section) (string, error) {
	const canonical = "VIDEO_SEARCH_ENDPOINTS"
	const old = "ELASTICSEARCH_CLUSTER_HOST"
	a, has := s.Lookup(canonical)
	b, prior := s.Lookup(old)
	if !has {
		return b, nil
	}
	if !prior || a == b {
		return a, nil
	}
	x, y := endpoints(a), endpoints(b)
	if len(x) == 0 || len(x) != len(y) {
		return "", configport.InvalidField(s, canonical)
	}
	for i, u := range x {
		if u.String() != y[i].String() {
			return "", configport.InvalidField(s, canonical)
		}
	}
	return a, nil
}
func Load(s configport.Section) (Access, error) {
	nodes, err := hosts(s)
	if err != nil {
		return Access{}, err
	}
	target, key, err := configport.Alias(s, "VIDEO_SEARCH_TARGET", "ELASTICSEARCH_VIDEO_INDEX")
	if err != nil {
		return Access{}, err
	}
	if strings.ContainsAny(target, `*,/?#\ `) || strings.HasPrefix(target, "_") || target == "." || target == ".." {
		return Access{}, configport.InvalidField(s, key)
	}
	out := Access{Read: Settings{Hosts: nodes, Index: target}, Write: Settings{Hosts: nodes, Index: target}}
	pairs := []struct {
		current, old string
		value        *string
	}{
		{"VIDEO_SEARCH_READ_USER", "ELASTICSEARCH_READ_USERNAME", &out.Read.User}, {"VIDEO_SEARCH_READ_PASSWORD", "ELASTICSEARCH_READ_PASSWORD", &out.Read.Password},
		{"VIDEO_SEARCH_WRITE_USER", "ELASTICSEARCH_WRITE_USERNAME", &out.Write.User}, {"VIDEO_SEARCH_WRITE_PASSWORD", "ELASTICSEARCH_WRITE_PASSWORD", &out.Write.Password},
	}
	legacyOnly := true
	for _, p := range pairs {
		v, field, e := configport.Alias(s, p.current, p.old)
		if e != nil {
			return Access{}, e
		}
		*p.value = v
		if v != "" {
			out.Split = true
			if field == p.current {
				legacyOnly = false
			}
		}
	}
	if !out.Split {
		user, _, e := configport.Alias(s, "VIDEO_SEARCH_SHARED_USER", "ELASTICSEARCH_ADMIN_USERNAME")
		if e != nil {
			return Access{}, e
		}
		pass, _, e := configport.Alias(s, "VIDEO_SEARCH_SHARED_PASSWORD", "ELASTICSEARCH_ADMIN_PASSWORD")
		if e != nil {
			return Access{}, e
		}
		out.Read.User = user
		out.Read.Password = pass
		out.Write = out.Read
		return out, nil
	}
	for _, p := range pairs {
		if *p.value == "" {
			key := p.current
			if legacyOnly {
				key = p.old
			}
			return Access{}, configport.InvalidField(s, key)
		}
	}
	return out, nil
}
