package marketcache

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/leap/backend/common"
	"github.com/leap/backend/internal/dto"
	"github.com/leap/backend/pkg/cachex"
	"github.com/samber/hot"
)

const (
	nsTokenList      cachex.Namespace = "market:token_list"
	nsTokenDetail    cachex.Namespace = "market:token_detail"
	nsAccountMarkets cachex.Namespace = "market:account_markets"

	ttlTokenList      = 15 * time.Second
	ttlTokenDetail    = 10 * time.Second
	ttlAccountMarkets = 5 * time.Minute

	memCapacity = 1024

	accountMarketsKey = "all"
)

var (
	initOnce sync.Once

	tokenListCache      *cachex.HybridCache[[]dto.TokenNewResponse]
	tokenDetailCache    *cachex.HybridCache[dto.TokenDetailResponse]
	accountMarketsCache *cachex.HybridCache[[]dto.AccountMarketResponse]
)

func ensure() {
	initOnce.Do(func() {
		tokenListCache = newJSONCache[[]dto.TokenNewResponse](nsTokenList)
		tokenDetailCache = newJSONCache[dto.TokenDetailResponse](nsTokenDetail)
		accountMarketsCache = newJSONCache[[]dto.AccountMarketResponse](nsAccountMarkets)
	})
}

func redisReady() bool {
	return common.RedisEnabled && common.RDB != nil
}

func newJSONCache[V any](ns cachex.Namespace) *cachex.HybridCache[V] {
	return cachex.NewHybridCache(cachex.HybridCacheConfig[V]{
		Namespace: ns,
		Redis:     common.RDB,
		RedisCodec: cachex.JSONCodec[V]{},
		RedisEnabled: func() bool {
			return common.RedisEnabled && common.RDB != nil
		},
		Memory: func() *hot.HotCache[string, V] {
			return hot.NewHotCache[string, V](hot.LRU, memCapacity).
				WithTTL(ttlTokenList).
				WithJanitor().
				Build()
		},
	})
}

// --- token list (new / trending) ---

func GetTokenList(key string) ([]dto.TokenNewResponse, bool) {
	ensure()
	v, found, err := tokenListCache.Get(key)
	if err != nil || !found {
		return nil, false
	}
	return cloneTokenList(v), true
}

func SetTokenList(key string, v []dto.TokenNewResponse) {
	ensure()
	_ = tokenListCache.SetWithTTL(key, cloneTokenList(v), ttlTokenList)
}

func TokenListKey(kind string, parts ...string) string {
	b := strings.Builder{}
	b.WriteString(kind)
	for _, p := range parts {
		b.WriteByte('|')
		b.WriteString(strings.TrimSpace(p))
	}
	return b.String()
}

// --- token detail ---

func GetTokenDetail(address string) (*dto.TokenDetailResponse, bool) {
	ensure()
	key := normalizeAddr(address)
	if key == "" {
		return nil, false
	}
	v, found, err := tokenDetailCache.Get(key)
	if err != nil || !found {
		return nil, false
	}
	out := v
	return &out, true
}

func SetTokenDetail(address string, v *dto.TokenDetailResponse) {
	ensure()
	if v == nil {
		return
	}
	key := normalizeAddr(address)
	if key == "" {
		return
	}
	_ = tokenDetailCache.SetWithTTL(key, *v, ttlTokenDetail)
}

// --- account markets (/market/markets) ---

func GetAccountMarkets() ([]dto.AccountMarketResponse, bool) {
	ensure()
	v, found, err := accountMarketsCache.Get(accountMarketsKey)
	if err != nil || !found {
		return nil, false
	}
	return cloneAccountMarkets(v), true
}

func SetAccountMarkets(v []dto.AccountMarketResponse) {
	ensure()
	_ = accountMarketsCache.SetWithTTL(accountMarketsKey, cloneAccountMarkets(v), ttlAccountMarkets)
}

func InvalidateAccountMarkets() {
	ensure()
	_, _ = accountMarketsCache.DeleteMany([]string{accountMarketsKey})
}

// --- invalidation (called after indexer DB commits) ---

func InvalidateLists() {
	ensure()
	_ = tokenListCache.Purge()
}

func InvalidateTokenDetail(address string) {
	ensure()
	key := normalizeAddr(address)
	if key == "" {
		return
	}
	_, _ = tokenDetailCache.DeleteMany([]string{key})
}

// InvalidateAfterMutation clears list caches and token detail entries touched by indexer writes.
func InvalidateAfterMutation(tokenAddresses []string, tradeTokenAddresses []string) {
	ensure()
	if len(tokenAddresses) == 0 && len(tradeTokenAddresses) == 0 {
		return
	}
	InvalidateLists()

	seen := make(map[string]struct{}, len(tokenAddresses)+len(tradeTokenAddresses))
	for _, a := range tokenAddresses {
		a = normalizeAddr(a)
		if a == "" {
			continue
		}
		if _, ok := seen[a]; ok {
			continue
		}
		seen[a] = struct{}{}
		InvalidateTokenDetail(a)
	}
	for _, a := range tradeTokenAddresses {
		a = normalizeAddr(a)
		if a == "" {
			continue
		}
		if _, ok := seen[a]; ok {
			continue
		}
		seen[a] = struct{}{}
		InvalidateTokenDetail(a)
	}
}

func normalizeAddr(address string) string {
	return strings.ToLower(strings.TrimSpace(address))
}

func cloneTokenList(in []dto.TokenNewResponse) []dto.TokenNewResponse {
	if in == nil {
		return []dto.TokenNewResponse{}
	}
	out := make([]dto.TokenNewResponse, len(in))
	copy(out, in)
	return out
}

func cloneAccountMarkets(in []dto.AccountMarketResponse) []dto.AccountMarketResponse {
	if in == nil {
		return []dto.AccountMarketResponse{}
	}
	out := make([]dto.AccountMarketResponse, len(in))
	for i := range in {
		out[i] = in[i]
		if in[i].Leverage != nil {
			lev := make([]dto.AccountLeverageTokenResponse, len(in[i].Leverage))
			copy(lev, in[i].Leverage)
			out[i].Leverage = lev
		}
	}
	return out
}

// DebugInfo is for tests / ops; not exposed via API yet.
func DebugInfo() string {
	ensure()
	mode := "memory"
	if redisReady() {
		mode = "redis"
	}
	return fmt.Sprintf("marketcache backend=%s", mode)
}
