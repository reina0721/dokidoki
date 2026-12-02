package dependency

import (
	"context"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/system/dependency/internal/channel"
)

func Load(ctx context.Context, section config.Section) (Settings, error) {
	var cfg Settings
	if err := ctx.Err(); err != nil {
		return cfg, err
	}
	for i, input := range inputs() {
		raw, _ := section.Lookup(input.key)
		if raw == "" {
			continue
		}
		p, valid := parsePolicy(raw)
		if !valid {
			return Settings{}, &config.FieldError{Field: input.key}
		}
		cfg.policies[i] = p
	}
	return cfg, nil
}

// Read the four exact fields once each. Standard JSON struct decoding would
// silently accept repeated or case-folded keys, changing the deployed policy.
func parsePolicy(raw string) (p channel.Policy, valid bool) {
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return p, false
	}
	seen := map[string]bool{}
	for d.More() {
		token, err := d.Token()
		key, ok := token.(string)
		if err != nil || !ok || seen[key] {
			return p, false
		}
		seen[key] = true
		value, err := d.Token()
		if err != nil {
			return p, false
		}
		switch key {
		case "timeout", "openFor":
			str, ok := value.(string)
			duration, err := time.ParseDuration(str)
			if !ok || err != nil || duration < 0 {
				return p, false
			}
			if key == "timeout" {
				p.Timeout = duration
			} else {
				p.OpenFor = duration
			}
		case "maxInFlight", "failures":
			number, ok := value.(json.Number)
			n, err := strconv.ParseUint(string(number), 10, 31)
			if !ok || err != nil {
				return p, false
			}
			if key == "failures" {
				p.Failures = uint32(n)
			} else {
				p.MaxInFlight = int(n)
			}
		default:
			return p, false
		}
	}
	token, err = d.Token()
	if err != nil || token != json.Delim('}') {
		return p, false
	}
	_, err = d.Token()
	return p, err == io.EOF && (p.Failures == 0) == (p.OpenFor == 0)
}
