package app

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"

	"licentivo-launch/internal/storage"
)

const maxSiteCacheEntries = 256

type siteCacheKey struct {
	env    string
	slug   string
	locale string
}

type siteCacheEntry struct {
	view    SiteView
	gen     uint64
	expires time.Time
}

type siteCache struct {
	ttl   time.Duration
	gen   atomic.Uint64
	mu    sync.RWMutex
	items map[siteCacheKey]siteCacheEntry
}

func newSiteCache(ttl time.Duration) *siteCache {
	return &siteCache{
		ttl:   ttl,
		items: make(map[siteCacheKey]siteCacheEntry),
	}
}

func (c *siteCache) get(key siteCacheKey) (SiteView, bool) {
	if c == nil {
		return SiteView{}, false
	}
	c.mu.RLock()
	entry, ok := c.items[key]
	c.mu.RUnlock()
	if !ok || entry.gen != c.gen.Load() || time.Now().After(entry.expires) {
		return SiteView{}, false
	}
	return entry.view, true
}

func (c *siteCache) put(key siteCacheKey, view SiteView, gen uint64) {
	if c == nil || gen != c.gen.Load() {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if gen != c.gen.Load() {
		return
	}
	if _, replacing := c.items[key]; !replacing && len(c.items) >= maxSiteCacheEntries {
		now := time.Now()
		var oldest siteCacheKey
		var earliest time.Time
		for k, v := range c.items {
			if now.After(v.expires) || v.gen != gen {
				delete(c.items, k)
			} else if earliest.IsZero() || v.expires.Before(earliest) {
				oldest, earliest = k, v.expires
			}
		}
		if len(c.items) >= maxSiteCacheEntries {
			delete(c.items, oldest)
		}
	}
	c.items[key] = siteCacheEntry{
		view:    view,
		gen:     gen,
		expires: time.Now().Add(c.ttl),
	}
}

func (c *siteCache) invalidate() {
	if c == nil {
		return
	}
	c.gen.Add(1)
	c.mu.Lock()
	clear(c.items)
	c.mu.Unlock()
}

func (s *Service) InvalidatePublicCache() {
	if s != nil && s.publicCache != nil {
		s.publicCache.invalidate()
	}
}

func (s *Service) StorefrontEntry(ctx context.Context) (installed bool, locale string, err error) {
	if s == nil {
		return false, "", ErrStorage
	}
	var settings storage.InstanceSettings
	if err := s.db.WithContext(ctx).Select("installation_completed_at").First(&settings, "id = ?", 1).Error; err != nil {
		return false, "", ErrStorage
	}
	if settings.InstallationCompletedAt == nil {
		return false, "", nil
	}
	return true, sourceLocale(s.db.WithContext(ctx)), nil
}

func appMigrations() []storage.MigrationStep {
	return []storage.MigrationStep{
		{
			ID: "2026-12-23-retire-site-ui-translations",
			Run: func(ctx context.Context, db *gorm.DB) error {
				if err := db.WithContext(ctx).Where("resource_type = ?", "site_ui").Delete(&storage.ContentTranslation{}).Error; err != nil {
					return err
				}
				return db.WithContext(ctx).Where("resource_type = ?", "site_ui").Delete(&storage.TranslationTask{}).Error
			},
		},
		{
			ID: "2026-12-23-payment-events-receipt-time",
			Run: func(ctx context.Context, db *gorm.DB) error {
				for {
					res := db.WithContext(ctx).Exec(
						"UPDATE payment_events SET available_at = received_at WHERE status = 'pending' AND attempts = 0 AND available_at = ? AND received_at <> ? LIMIT 1000",
						"2000-01-01 00:00:00", "2000-01-01 00:00:00",
					)
					if res.Error != nil {
						return res.Error
					}
					if res.RowsAffected < 1000 {
						return nil
					}
				}
			},
		},
	}
}
