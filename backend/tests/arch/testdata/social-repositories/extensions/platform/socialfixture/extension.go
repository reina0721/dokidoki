package socialfixture

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type Files struct {
	dir string
	mu  sync.Mutex
}

type Inputs struct{ Dir string }
type Providers struct {
	Files  *Files
	Covers Covers
}
type Covers struct{}

func (Covers) GroupCover(context.Context, string) (string, string, error) {
	return "", "", errors.New("unexpected upload")
}
func Load(ctx context.Context, section config.Section) (string, error) {
	dir, _ := section.Lookup("SOCIAL_FIXTURE_DIRECTORY")
	if dir == "" {
		return "", errors.New("missing fixture directory")
	}
	return dir, ctx.Err()
}
func Register(in Inputs) (ports Providers, err error) {
	return Providers{Files: &Files{dir: in.Dir}}, nil
}
func (f *Files) Read(ctx context.Context, collection string, out any) error {
	raw, err := os.ReadFile(filepath.Join(f.dir, "facts.json"))
	if err != nil {
		return err
	}
	var rows map[string]json.RawMessage
	if err = json.Unmarshal(raw, &rows); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return json.Unmarshal(rows[collection], out)
}
func (f *Files) Vote(ctx context.Context, ref, actor string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	path := filepath.Join(f.dir, "votes.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var counts map[string]map[string]int
	if err = json.Unmarshal(raw, &counts); err != nil {
		return 0, err
	}
	votes, ok := counts[ref]
	if !ok {
		return 0, errors.New("unknown video")
	}
	votes[actor] = 1
	raw, err = json.Marshal(counts)
	if err != nil {
		return 0, err
	}
	return int64(len(votes)), os.WriteFile(path, raw, 0600)
}
