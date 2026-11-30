package cache

import (
	"sync"
	"time"
)

const CacheCleanupInterval = 10 * time.Minute

var cacheCleanupOnce sync.Once

func startCacheCleanup() {
	go func() {
		ticker := time.NewTicker(CacheCleanupInterval)
		defer ticker.Stop()
		for range ticker.C {
			purgeExpiredCaches()
		}
	}()
}

func purgeExpiredCaches() {
	now := time.Now()
	purgeExpiredCodexReasoningReplayCache(now)
	purgeExpiredXAIReasoningReplayCache(now)
	purgeExpiredClaudeThinkingReplayCache(now)
	purgeExpiredClaudeWebSearchResultCache(now)
}
