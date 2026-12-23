package pendingalbum

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	coreredis "github.com/vincentchyu/sonic-lens/core/redis"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

const pendingMBCandidatesCacheTTL = 24 * time.Hour

type pendingMBCandidatesCacheEntry struct {
	Candidates []*model.ReleaseMB `json:"candidates"`
	CachedAt   time.Time          `json:"cached_at"`
}

// PendingMBCandidatesResult 描述带缓存元信息的待归因工单 MB 候选返回。
type PendingMBCandidatesResult struct {
	Candidates []*model.ReleaseMB `json:"candidates"`
	Cached     bool               `json:"cached"`
	CachedAt   *time.Time         `json:"cached_at,omitempty"`
}

var (
	pendingMBCacheMu  sync.RWMutex
	pendingMBCacheMem = make(map[int64]pendingMBCandidatesCacheEntry)
)

func pendingMBCandidatesRedisKey(workItemID int64) string {
	return fmt.Sprintf("pending_album:mb_candidates:%d", workItemID)
}

func getPendingMBCandidatesCache(ctx context.Context, workItemID int64) (*pendingMBCandidatesCacheEntry, bool) {
	if workItemID <= 0 {
		return nil, false
	}
	if client := coreredis.GetRedisClient(); client != nil {
		raw, err := client.Get(ctx, pendingMBCandidatesRedisKey(workItemID)).Bytes()
		if err == nil && len(raw) > 0 {
			var entry pendingMBCandidatesCacheEntry
			if jsonErr := json.Unmarshal(raw, &entry); jsonErr == nil {
				return &entry, true
			}
		}
	}

	pendingMBCacheMu.RLock()
	entry, ok := pendingMBCacheMem[workItemID]
	pendingMBCacheMu.RUnlock()
	if !ok {
		return nil, false
	}
	if time.Since(entry.CachedAt) > pendingMBCandidatesCacheTTL {
		pendingMBCacheMu.Lock()
		delete(pendingMBCacheMem, workItemID)
		pendingMBCacheMu.Unlock()
		return nil, false
	}
	return &entry, true
}

func setPendingMBCandidatesCache(ctx context.Context, workItemID int64, candidates []*model.ReleaseMB) time.Time {
	now := time.Now()
	if workItemID <= 0 {
		return now
	}
	entry := pendingMBCandidatesCacheEntry{
		Candidates: candidates,
		CachedAt:   now,
	}
	if client := coreredis.GetRedisClient(); client != nil {
		if raw, err := json.Marshal(entry); err == nil {
			_ = client.Set(ctx, pendingMBCandidatesRedisKey(workItemID), raw, pendingMBCandidatesCacheTTL).Err()
		}
	}
	pendingMBCacheMu.Lock()
	pendingMBCacheMem[workItemID] = entry
	pendingMBCacheMu.Unlock()
	return now
}

// InvalidatePendingAlbumMBReleasesCache 清理指定待归因工单的 MB 候选缓存。
func InvalidatePendingAlbumMBReleasesCache(ctx context.Context, workItemID int64) {
	if workItemID <= 0 {
		return
	}
	if client := coreredis.GetRedisClient(); client != nil {
		_ = client.Del(ctx, pendingMBCandidatesRedisKey(workItemID)).Err()
	}
	pendingMBCacheMu.Lock()
	delete(pendingMBCacheMem, workItemID)
	pendingMBCacheMu.Unlock()
}

// GetCachedPendingAlbumMBReleases 仅读取待归因工单的 MB 候选缓存，不触发外部 MusicBrainz 请求。
func (s *serviceImpl) GetCachedPendingAlbumMBReleases(ctx context.Context, workItemID int64) (*PendingMBCandidatesResult, error) {
	if entry, ok := getPendingMBCandidatesCache(ctx, workItemID); ok {
		ts := entry.CachedAt
		return &PendingMBCandidatesResult{
			Candidates: entry.Candidates,
			Cached:     true,
			CachedAt:   &ts,
		}, nil
	}
	return &PendingMBCandidatesResult{
		Candidates: []*model.ReleaseMB{},
		Cached:     false,
	}, nil
}

// SearchPendingAlbumMBReleasesWithOptions 按缓存策略检索待归因工单的 MB 候选；force=false 时优先复用缓存。
func (s *serviceImpl) SearchPendingAlbumMBReleasesWithOptions(
	ctx context.Context,
	workItemID int64,
	force bool,
) (*PendingMBCandidatesResult, error) {
	if !force {
		if entry, ok := getPendingMBCandidatesCache(ctx, workItemID); ok {
			ts := entry.CachedAt
			return &PendingMBCandidatesResult{
				Candidates: entry.Candidates,
				Cached:     true,
				CachedAt:   &ts,
			}, nil
		}
	}
	candidates, err := s.searchPendingAlbumMBReleasesLive(ctx, workItemID)
	if err != nil {
		return nil, err
	}
	cachedAt := setPendingMBCandidatesCache(ctx, workItemID, candidates)
	return &PendingMBCandidatesResult{
		Candidates: candidates,
		Cached:     false,
		CachedAt:   &cachedAt,
	}, nil
}
