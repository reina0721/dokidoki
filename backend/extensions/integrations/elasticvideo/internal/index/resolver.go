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
	"sync/atomic"

	"github.com/elastic/elastic-transport-go/v8/elastictransport"
)

// Index addresses the same physical index for publishing, searching and removal.
type Index struct {
	index     string
	resolved  atomic.Pointer[string]
	transport *elastictransport.Client
}

func New(name string, client *elastictransport.Client) *Index {
	return &Index{index: name, transport: client}
}

func (s *Index) Enabled() bool { return s != nil && s.transport != nil }

func (s *Index) request(ctx context.Context, method, path string, payload, out any) error {
	if !s.Enabled() {
		return errors.New("video search is unconfigured")
	}
	name, err := s.indexName(ctx)
	if err != nil {
		return err
	}
	return s.do(ctx, method, url.PathEscape(name)+"/"+path, payload, out)
}

func (s *Index) indexName(ctx context.Context) (string, error) {
	if s.index != "" {
		return s.index, nil
	}
	if name := s.resolved.Load(); name != nil {
		return *name, nil
	}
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
	s.resolved.CompareAndSwap(nil, &name)
	return *s.resolved.Load(), nil
}

func (s *Index) do(ctx context.Context, method, path string, payload, out any) error {
	var data []byte
	if payload != nil {
		var err error
		data, err = json.Marshal(payload)
		if err != nil {
			return err
		}
	}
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
