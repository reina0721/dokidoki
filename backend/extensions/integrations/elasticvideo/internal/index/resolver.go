package index

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/elastic/elastic-transport-go/v8/elastictransport"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
)

// Index addresses the same physical index for publishing, searching and removal.
type Index struct {
	metadata  *Index
	index     string
	lookup    *discovery
	transport *elastictransport.Client
	gate      dependency.Gate
}

func New(name string, client *elastictransport.Client) *Index {
	return NewGated(name, client, nil)
}

func NewGated(name string, client *elastictransport.Client, gate dependency.Gate) *Index {
	s := &Index{index: name, transport: client, gate: gate}
	if name == "" && client != nil {
		s.lookup = &discovery{stopped: make(chan struct{})}
	}
	return s
}

// WithWriteTransport preserves the reader's authoritative index selection even
// when the write principal has a different view of cluster metadata.
func (s *Index) WithWriteTransport(client *elastictransport.Client) *Index {
	return &Index{metadata: s, transport: client, gate: s.gate}
}

func (s *Index) Enabled() bool { return s != nil && s.transport != nil }

func (s *Index) request(ctx context.Context, method, path string, payload, out any, acknowledge func() error) (err error) {
	if !s.Enabled() {
		return errors.New("video search is unconfigured")
	}
	work, finish, err := dependency.Begin(ctx, s.gate)
	if err != nil {
		return err
	}
	upstream := true
	defer func() { finish(upstream && err != nil && ctx.Err() == nil) }()
	locator := s
	if s.metadata != nil {
		locator = s.metadata
	}
	name, charge, err := locator.indexName(work)
	if err != nil {
		upstream = charge
		return err
	}
	data, err := json.Marshal(payload)
	if err != nil {
		upstream = false
		return err
	}
	if err := s.do(work, method, url.PathEscape(name)+"/"+path, data, out); err != nil {
		return err
	}
	return acknowledge()
}

func (s *Index) discover(ctx context.Context) (string, error) {
	type entry struct{ Name string }
	var matches struct {
		Indices []entry
		Aliases []entry
	}
	err := s.do(ctx, http.MethodGet, "_resolve/index/search-*-video-elasticsearch?allow_no_indices=true", nil, &matches)
	if err != nil {
		return "", err
	}
	if matches.Indices == nil && matches.Aliases == nil {
		return "", errors.New("invalid video index metadata")
	}
	names := append(matches.Indices, matches.Aliases...)
	name := "search-dokidoki-video-elasticsearch"
	if len(names) > 1 {
		return "", errors.New("multiple video indices match; set ELASTICSEARCH_VIDEO_INDEX")
	}
	if len(names) == 1 {
		name = names[0].Name
		if name == "" {
			return "", errors.New("missing video index name")
		}
	}
	return name, nil
}

func (s *Index) do(ctx context.Context, method, path string, data []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, "/"+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.transport.Perform(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("video search HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out)
}
