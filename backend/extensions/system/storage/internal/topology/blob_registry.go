package topology

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

// ObjectStoreCollection gathers object stores contributed passively to slot "storage.object-stores@1"
// and implements objectstore.Store by delegating to the primary contributed store so Quadrant-0 system
// units (panoramic backup and cold audit archiving) carry zero upward dependency edges on integrations.
type ObjectStoreCollection struct {
	mu      sync.RWMutex
	byID    map[string]objectstore.Store
	primary objectstore.Store
}

var (
	_ objectstore.ProviderSink      = (*ObjectStoreCollection)(nil)
	_ objectstore.Store             = (*ObjectStoreCollection)(nil)
	_ storageport.BlobQuotaReporter = (*ObjectStoreCollection)(nil)
)

// NewObjectStoreCollection constructs an empty ObjectStoreCollection.
func NewObjectStoreCollection() *ObjectStoreCollection {
	return &ObjectStoreCollection{
		byID: map[string]objectstore.Store{},
	}
}

// ObjectStoreID returns the stable contribution identity of entry.
func (c *ObjectStoreCollection) ObjectStoreID(entry objectstore.ProviderEntry) string {
	return strings.TrimSpace(entry.ID)
}

// AddObjectStore registers one passive objectstore.Store contribution.
func (c *ObjectStoreCollection) AddObjectStore(entry objectstore.ProviderEntry) error {
	id := strings.TrimSpace(entry.ID)
	if id == "" || entry.Store == nil {
		return fmt.Errorf("storage object store contribution %q requires ID and Store", entry.ID)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.byID[id]; exists {
		return fmt.Errorf("duplicate storage object store contribution ID %q", id)
	}
	c.byID[id] = entry.Store
	if c.primary == nil || id == "default" {
		c.primary = entry.Store
	}
	return nil
}

func (c *ObjectStoreCollection) active() (objectstore.Store, error) {
	if c == nil {
		return nil, objectstore.ErrUnavailable
	}
	c.mu.RLock()
	st := c.primary
	c.mu.RUnlock()
	if st == nil {
		return nil, objectstore.ErrUnavailable
	}
	return st, nil
}

func (c *ObjectStoreCollection) DriverName() string {
	st, err := c.active()
	if err != nil {
		return ""
	}
	return st.DriverName()
}

func (c *ObjectStoreCollection) PutObject(ctx context.Context, in objectstore.PutInput) (objectstore.ObjectInfo, error) {
	st, err := c.active()
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	return st.PutObject(ctx, in)
}

func (c *ObjectStoreCollection) GetObject(ctx context.Context, in objectstore.GetInput) (objectstore.GetOutput, error) {
	st, err := c.active()
	if err != nil {
		return objectstore.GetOutput{}, err
	}
	return st.GetObject(ctx, in)
}

func (c *ObjectStoreCollection) HeadObject(ctx context.Context, key string) (objectstore.ObjectInfo, error) {
	st, err := c.active()
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	return st.HeadObject(ctx, key)
}

func (c *ObjectStoreCollection) DeleteObject(ctx context.Context, key string) error {
	st, err := c.active()
	if err != nil {
		return err
	}
	return st.DeleteObject(ctx, key)
}

func (c *ObjectStoreCollection) ListPrefix(ctx context.Context, prefix string, maxKeys int, continuationToken string) (objectstore.ListOutput, error) {
	st, err := c.active()
	if err != nil {
		return objectstore.ListOutput{}, err
	}
	return st.ListPrefix(ctx, prefix, maxKeys, continuationToken)
}

func (c *ObjectStoreCollection) PresignPut(ctx context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	st, err := c.active()
	if err != nil {
		return objectstore.PresignGrant{}, err
	}
	return st.PresignPut(ctx, in)
}

func (c *ObjectStoreCollection) PresignGet(ctx context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	st, err := c.active()
	if err != nil {
		return objectstore.PresignGrant{}, err
	}
	return st.PresignGet(ctx, in)
}

func (c *ObjectStoreCollection) InitMultipart(ctx context.Context, key, contentType string) (objectstore.MultipartInit, error) {
	st, err := c.active()
	if err != nil {
		return objectstore.MultipartInit{}, err
	}
	return st.InitMultipart(ctx, key, contentType)
}

func (c *ObjectStoreCollection) PresignUploadPart(ctx context.Context, key, uploadID string, partNumber int32, expires time.Duration) (objectstore.PresignGrant, error) {
	st, err := c.active()
	if err != nil {
		return objectstore.PresignGrant{}, err
	}
	return st.PresignUploadPart(ctx, key, uploadID, partNumber, expires)
}

func (c *ObjectStoreCollection) CompleteMultipart(ctx context.Context, key, uploadID string, parts []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	st, err := c.active()
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	return st.CompleteMultipart(ctx, key, uploadID, parts)
}

func (c *ObjectStoreCollection) AbortMultipart(ctx context.Context, key, uploadID string) error {
	st, err := c.active()
	if err != nil {
		return err
	}
	return st.AbortMultipart(ctx, key, uploadID)
}

func (c *ObjectStoreCollection) UploadPartStream(ctx context.Context, key, uploadID string, partNumber int32, body io.Reader, size int64) (string, error) {
	st, err := c.active()
	if err != nil {
		return "", err
	}
	up, ok := st.(objectstore.MultipartUploader)
	if !ok {
		return "", objectstore.ErrUnavailable
	}
	return up.UploadPartStream(ctx, key, uploadID, partNumber, body, size)
}

// BlobQuotaStatuses aggregates SoftQuotaGB usage telemetry across all registered object stores.
func (c *ObjectStoreCollection) BlobQuotaStatuses() []storageport.BlobQuotaStatus {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	stores := make([]objectstore.Store, 0, len(c.byID))
	for _, st := range c.byID {
		stores = append(stores, st)
	}
	c.mu.RUnlock()

	var out []storageport.BlobQuotaStatus
	for _, st := range stores {
		if qr, ok := st.(storageport.BlobQuotaReporter); ok {
			out = append(out, qr.BlobQuotaStatuses()...)
		}
	}
	return out
}

// BlobMigratorCollection gathers online blob migrators contributed passively to slot "storage.blob-migrators@1".
type BlobMigratorCollection struct {
	mu      sync.RWMutex
	byID    map[string]storageport.BlobMigrator
	primary *storageport.BlobMigrator
}

var _ storageport.BlobMigratorSink = (*BlobMigratorCollection)(nil)

// NewBlobMigratorCollection constructs an empty BlobMigratorCollection.
func NewBlobMigratorCollection() *BlobMigratorCollection {
	return &BlobMigratorCollection{
		byID: map[string]storageport.BlobMigrator{},
	}
}

// BlobMigratorID returns the stable contribution identity of m.
func (c *BlobMigratorCollection) BlobMigratorID(m storageport.BlobMigrator) string {
	return strings.TrimSpace(m.ID)
}

// AddBlobMigrator registers one passive BlobMigrator contribution.
func (c *BlobMigratorCollection) AddBlobMigrator(m storageport.BlobMigrator) error {
	id := strings.TrimSpace(m.ID)
	if id == "" || m.CopyAll == nil {
		return fmt.Errorf("storage blob migrator %q requires ID and CopyAll function", m.ID)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.byID[id]; exists {
		return fmt.Errorf("duplicate storage blob migrator ID %q", id)
	}
	cp := m
	cp.ID = id
	c.byID[id] = cp
	if c.primary == nil {
		c.primary = &cp
	}
	return nil
}

// Primary returns the active BlobMigrator if registered.
func (c *BlobMigratorCollection) Primary() (storageport.BlobMigrator, bool) {
	if c == nil {
		return storageport.BlobMigrator{}, false
	}
	c.mu.RLock()
	p := c.primary
	c.mu.RUnlock()
	if p == nil {
		return storageport.BlobMigrator{}, false
	}
	return *p, true
}
