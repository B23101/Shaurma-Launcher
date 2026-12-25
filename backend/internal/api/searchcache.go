package api

import (
	"sync"
	"time"
)

// Кеш відповідей пошуку Modrinth з дедуплікацією одночасних запитів.
const searchCacheTTL = 5 * time.Minute
const searchCacheMax = 200

// searchCacheMaxBytes — бюджет пам'яті кешу за вагою відповідей.
const searchCacheMaxBytes = 6 << 20

type searchCacheItem struct {
	data []byte
	at   time.Time
}

type searchInflight struct {
	wg   sync.WaitGroup
	data []byte
	err  error
}

var (
	searchCacheMu sync.Mutex
	searchCache   = map[string]searchCacheItem{}
	searchFlight  = map[string]*searchInflight{}
)

// searchCacheGet повертає кешовану відповідь або викликає fetch.
func searchCacheGet(key string, fetch func() ([]byte, error)) ([]byte, error) {
	searchCacheMu.Lock()
	if it, ok := searchCache[key]; ok && time.Since(it.at) < searchCacheTTL {
		searchCacheMu.Unlock()
		return it.data, nil
	}
	if fl, ok := searchFlight[key]; ok {
		searchCacheMu.Unlock()
		fl.wg.Wait()
		return fl.data, fl.err
	}
	fl := &searchInflight{}
	fl.wg.Add(1)
	searchFlight[key] = fl
	searchCacheMu.Unlock()

	fl.data, fl.err = fetch()

	searchCacheMu.Lock()
	delete(searchFlight, key)
	if fl.err == nil {
		pruneSearchCacheLocked(len(fl.data))
		if len(searchCache) >= searchCacheMax {
			var oldestKey string
			var oldest time.Time
			for k, v := range searchCache {
				if time.Since(v.at) >= searchCacheTTL {
					delete(searchCache, k)
					continue
				}
				if oldestKey == "" || v.at.Before(oldest) {
					oldestKey, oldest = k, v.at
				}
			}
			if len(searchCache) >= searchCacheMax && oldestKey != "" {
				delete(searchCache, oldestKey)
			}
		}
		searchCache[key] = searchCacheItem{data: fl.data, at: time.Now()}
	}
	searchCacheMu.Unlock()
	fl.wg.Done()
	return fl.data, fl.err
}

// pruneSearchCacheLocked прибирає прострочені записи, а потім найдавніші, доки кеш не вкладеться в ліміт разом із новим.
func pruneSearchCacheLocked(incoming int) {
	total := incoming
	for k, v := range searchCache {
		if time.Since(v.at) >= searchCacheTTL {
			delete(searchCache, k)
			continue
		}
		total += len(v.data)
	}
	for total > searchCacheMaxBytes && len(searchCache) > 0 {
		var oldestKey string
		var oldest time.Time
		for k, v := range searchCache {
			if oldestKey == "" || v.at.Before(oldest) {
				oldestKey, oldest = k, v.at
			}
		}
		total -= len(searchCache[oldestKey].data)
		delete(searchCache, oldestKey)
	}
}
