package publicdetail

import (
	"container/list"
	"sync"
	"sync/atomic"
	"time"
)

const (
	shardCount = 16
	maxEntries = 4096
	maxBytes   = 32 << 20
	maxItem    = 64 << 10
)

type Version struct {
	Video, Author                 string
	VideoRevision, AuthorRevision int64
}
type key struct {
	namespace string // source epoch; the owning instance is videos/public-detail format 1
	id        int64
	version   Version
}
type item struct {
	key     key
	raw     []byte
	expires time.Time
}
type shard struct {
	sync.Mutex
	table   map[int64]*list.Element
	recent  list.List
	bytes   int
	retired atomic.Int64
}

func (s *shard) remove(e *list.Element) {
	entry := e.Value.(item)
	delete(s.table, entry.key.id)
	s.bytes -= cap(entry.raw)
	s.retired.Add(int64(cap(entry.raw)))
	s.recent.Remove(e)
}
func (s *shard) get(k key, now time.Time) []byte {
	s.Lock()
	defer s.Unlock()
	e := s.table[k.id]
	if e == nil {
		return nil
	}
	entry := e.Value.(item)
	if entry.key != k || !now.Before(entry.expires) {
		s.remove(e)
		return nil
	}
	s.recent.MoveToFront(e)
	return entry.raw
}
func (s *shard) put(k key, raw []byte, now time.Time) {
	if len(raw) == 0 || cap(raw) > maxItem {
		return
	}
	s.Lock()
	defer s.Unlock()
	if s.table == nil {
		s.table = make(map[int64]*list.Element)
	}
	if old := s.table[k.id]; old != nil {
		s.remove(old)
	}
	for s.recent.Len() >= maxEntries/shardCount || s.bytes+cap(raw) > maxBytes/shardCount {
		s.remove(s.recent.Back())
	}
	jitter := time.Duration(uint64(k.id) * 11400714819323198485 % uint64(10*time.Second))
	s.table[k.id] = s.recent.PushFront(item{k, raw, now.Add(25*time.Second + jitter)})
	s.bytes += cap(raw)
}
