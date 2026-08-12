package indexer

import (
	"context"
	"strings"

	ethcommon "github.com/ethereum/go-ethereum/common"
	"github.com/leap/backend/internal/marketcache"
	"github.com/leap/backend/internal/model"
)

// SyncTokenBondingCurve refreshes bonding_curve_volume/progress from on-chain raisedUsdc.
func SyncTokenBondingCurve(ctx context.Context, address string) error {
	address = strings.TrimSpace(address)
	if address == "" {
		return nil
	}

	cfg := LoadConfig()
	if !cfg.Enabled() || cfg.BondingAddress == "" {
		return nil
	}

	token, err := model.GetTokenByAddress(address)
	if err != nil || token == nil {
		return err
	}

	scanner, err := NewScanner(cfg)
	if err != nil {
		return err
	}
	defer scanner.Close()

	scanner.syncBondingCurveFromChain(ctx, token, ethcommon.HexToAddress(address))
	scanner.syncTokenGraduation(ctx, token, ethcommon.HexToAddress(address))
	scanner.refreshTokenMarketFields(ctx, token, ethcommon.HexToAddress(address))
	if err := model.UpsertToken(token); err != nil {
		return err
	}
	// Detail/trades keys only: list caches expire via short TTL to avoid thrashing on read-path sync.
	marketcache.InvalidateTokenDetail(address)
	return nil
}

// SyncTokenCreatorFromChain refreshes tokens.creator from on-chain creatorOf.
func SyncTokenCreatorFromChain(ctx context.Context, address string) error {
	address = strings.TrimSpace(address)
	if address == "" {
		return nil
	}

	cfg := LoadConfig()
	if !cfg.Enabled() || cfg.BondingAddress == "" {
		return nil
	}

	token, err := model.GetTokenByAddress(address)
	if err != nil || token == nil {
		return err
	}

	scanner, err := NewScanner(cfg)
	if err != nil {
		return err
	}
	defer scanner.Close()

	scanner.syncCreatorFromChain(ctx, token, ethcommon.HexToAddress(address))
	if err := model.UpsertToken(token); err != nil {
		return err
	}
	marketcache.InvalidateTokenDetail(address)
	return nil
}
