package sites

import "github.com/oliverhaas/djangogo/orm"

// CacheKeys returns the keys of the cache of db with the IDs of their sites,
// Django's SITE_CACHE.
func CacheKeys(db *orm.DB) map[any]int64 {
	c := cacheFor(db)
	c.mu.Lock()
	defer c.mu.Unlock()
	keys := make(map[any]int64, len(c.sites))
	for key, site := range c.sites {
		keys[key] = site.ID
	}
	return keys
}
