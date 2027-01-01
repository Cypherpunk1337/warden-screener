package api

import (
	"context"

	"warden/services/symbols/internal/database"
)

type BinanceSpotProvider struct {
	repo *database.BinanceSpotSymbolRepo
}

func NewBinanceSpotProvider(repo *database.BinanceSpotSymbolRepo) *BinanceSpotProvider {
	return &BinanceSpotProvider{repo: repo}
}

func (p *BinanceSpotProvider) GetActive(ctx context.Context) ([]SymbolResponse, error) {
	symbols, err := p.repo.GetActive(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]SymbolResponse, len(symbols))
	for i, s := range symbols {
		result[i] = SymbolResponse{
			Symbol:    s.Symbol,
			Status:    s.Status,
			BaseAsset: s.BaseAsset,
			TickSize:  s.TickSize,
		}
	}
	return result, nil
}

type BinanceFuturesProvider struct {
	repo *database.BinanceFuturesSymbolRepo
}

func NewBinanceFuturesProvider(repo *database.BinanceFuturesSymbolRepo) *BinanceFuturesProvider {
	return &BinanceFuturesProvider{repo: repo}
}

func (p *BinanceFuturesProvider) GetActive(ctx context.Context) ([]SymbolResponse, error) {
	symbols, err := p.repo.GetActive(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]SymbolResponse, len(symbols))
	for i, s := range symbols {
		result[i] = SymbolResponse{
			Symbol:    s.Symbol,
			Status:    s.Status,
			BaseAsset: s.BaseAsset,
			TickSize:  s.TickSize,
		}
	}
	return result, nil
}

type BybitSpotProvider struct {
	repo *database.BybitSpotSymbolRepo
}

func NewBybitSpotProvider(repo *database.BybitSpotSymbolRepo) *BybitSpotProvider {
	return &BybitSpotProvider{repo: repo}
}

func (p *BybitSpotProvider) GetActive(ctx context.Context) ([]SymbolResponse, error) {
	symbols, err := p.repo.GetActive(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]SymbolResponse, len(symbols))
	for i, s := range symbols {
		result[i] = SymbolResponse{
			Symbol:    s.Symbol,
			Status:    s.Status,
			BaseAsset: s.BaseAsset,
			TickSize:  s.TickSize,
		}
	}
	return result, nil
}

type BybitLinearProvider struct {
	repo *database.BybitLinearSymbolRepo
}

func NewBybitLinearProvider(repo *database.BybitLinearSymbolRepo) *BybitLinearProvider {
	return &BybitLinearProvider{repo: repo}
}

func (p *BybitLinearProvider) GetActive(ctx context.Context) ([]SymbolResponse, error) {
	symbols, err := p.repo.GetActive(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]SymbolResponse, len(symbols))
	for i, s := range symbols {
		result[i] = SymbolResponse{
			Symbol:    s.Symbol,
			Status:    s.Status,
			BaseAsset: s.BaseAsset,
			TickSize:  s.TickSize,
		}
	}
	return result, nil
}

type BitgetSpotProvider struct {
	repo *database.BitgetSpotSymbolRepo
}

func NewBitgetSpotProvider(repo *database.BitgetSpotSymbolRepo) *BitgetSpotProvider {
	return &BitgetSpotProvider{repo: repo}
}

func (p *BitgetSpotProvider) GetActive(ctx context.Context) ([]SymbolResponse, error) {
	symbols, err := p.repo.GetActive(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]SymbolResponse, len(symbols))
	for i, s := range symbols {
		result[i] = SymbolResponse{
			Symbol:    s.Symbol,
			Status:    s.Status,
			BaseAsset: s.BaseAsset,
			TickSize:  s.TickSize,
		}
	}
	return result, nil
}

type BitgetFuturesProvider struct {
	repo *database.BitgetFuturesSymbolRepo
}

func NewBitgetFuturesProvider(repo *database.BitgetFuturesSymbolRepo) *BitgetFuturesProvider {
	return &BitgetFuturesProvider{repo: repo}
}

func (p *BitgetFuturesProvider) GetActive(ctx context.Context) ([]SymbolResponse, error) {
	symbols, err := p.repo.GetActive(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]SymbolResponse, len(symbols))
	for i, s := range symbols {
		result[i] = SymbolResponse{
			Symbol:    s.Symbol,
			Status:    s.Status,
			BaseAsset: s.BaseAsset,
			TickSize:  s.TickSize,
		}
	}
	return result, nil
}

type GateSpotProvider struct {
	repo *database.GateSpotSymbolRepo
}

func NewGateSpotProvider(repo *database.GateSpotSymbolRepo) *GateSpotProvider {
	return &GateSpotProvider{repo: repo}
}

func (p *GateSpotProvider) GetActive(ctx context.Context) ([]SymbolResponse, error) {
	symbols, err := p.repo.GetActive(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]SymbolResponse, len(symbols))
	for i, s := range symbols {
		result[i] = SymbolResponse{
			Symbol:    s.Symbol,
			Status:    s.Status,
			BaseAsset: s.BaseAsset,
			TickSize:  s.TickSize,
		}
	}
	return result, nil
}

type GateFuturesProvider struct {
	repo *database.GateFuturesSymbolRepo
}

func NewGateFuturesProvider(repo *database.GateFuturesSymbolRepo) *GateFuturesProvider {
	return &GateFuturesProvider{repo: repo}
}

func (p *GateFuturesProvider) GetActive(ctx context.Context) ([]SymbolResponse, error) {
	symbols, err := p.repo.GetActive(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]SymbolResponse, len(symbols))
	for i, s := range symbols {
		result[i] = SymbolResponse{
			Symbol:           s.Symbol,
			Status:           s.Status,
			BaseAsset:        s.BaseAsset,
			TickSize:         s.TickSize,
			QuantoMultiplier: s.QuantoMultiplier,
		}
	}
	return result, nil
}

type AsterSpotProvider struct {
	repo *database.AsterSpotSymbolRepo
}

func NewAsterSpotProvider(repo *database.AsterSpotSymbolRepo) *AsterSpotProvider {
	return &AsterSpotProvider{repo: repo}
}

func (p *AsterSpotProvider) GetActive(ctx context.Context) ([]SymbolResponse, error) {
	symbols, err := p.repo.GetActive(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]SymbolResponse, len(symbols))
	for i, s := range symbols {
		result[i] = SymbolResponse{
			Symbol:    s.Symbol,
			Status:    s.Status,
			BaseAsset: s.BaseAsset,
			TickSize:  s.TickSize,
		}
	}
	return result, nil
}

type AsterFuturesProvider struct {
	repo *database.AsterFuturesSymbolRepo
}

func NewAsterFuturesProvider(repo *database.AsterFuturesSymbolRepo) *AsterFuturesProvider {
	return &AsterFuturesProvider{repo: repo}
}

func (p *AsterFuturesProvider) GetActive(ctx context.Context) ([]SymbolResponse, error) {
	symbols, err := p.repo.GetActive(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]SymbolResponse, len(symbols))
	for i, s := range symbols {
		result[i] = SymbolResponse{
			Symbol:    s.Symbol,
			Status:    s.Status,
			BaseAsset: s.BaseAsset,
			TickSize:  s.TickSize,
		}
	}
	return result, nil
}

type KucoinSpotProvider struct {
	repo *database.KucoinSpotSymbolRepo
}

func NewKucoinSpotProvider(repo *database.KucoinSpotSymbolRepo) *KucoinSpotProvider {
	return &KucoinSpotProvider{repo: repo}
}

func (p *KucoinSpotProvider) GetActive(ctx context.Context) ([]SymbolResponse, error) {
	symbols, err := p.repo.GetActive(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]SymbolResponse, len(symbols))
	for i, s := range symbols {
		result[i] = SymbolResponse{
			Symbol:    s.Symbol,
			Status:    s.Status,
			BaseAsset: s.BaseAsset,
			TickSize:  s.TickSize,
		}
	}
	return result, nil
}

type KucoinFuturesProvider struct {
	repo *database.KucoinFuturesSymbolRepo
}

func NewKucoinFuturesProvider(repo *database.KucoinFuturesSymbolRepo) *KucoinFuturesProvider {
	return &KucoinFuturesProvider{repo: repo}
}

func (p *KucoinFuturesProvider) GetActive(ctx context.Context) ([]SymbolResponse, error) {
	symbols, err := p.repo.GetActive(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]SymbolResponse, len(symbols))
	for i, s := range symbols {
		result[i] = SymbolResponse{
			Symbol:     s.Symbol,
			Status:     s.Status,
			BaseAsset:  s.BaseAsset,
			TickSize:   s.TickSize,
			Multiplier: s.Multiplier,
		}
	}
	return result, nil
}

type OkxSpotProvider struct {
	repo *database.OkxSpotSymbolRepo
}

func NewOkxSpotProvider(repo *database.OkxSpotSymbolRepo) *OkxSpotProvider {
	return &OkxSpotProvider{repo: repo}
}

func (p *OkxSpotProvider) GetActive(ctx context.Context) ([]SymbolResponse, error) {
	symbols, err := p.repo.GetActive(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]SymbolResponse, len(symbols))
	for i, s := range symbols {
		result[i] = SymbolResponse{
			Symbol:    s.Symbol,
			Status:    s.Status,
			BaseAsset: s.BaseAsset,
			TickSize:  s.TickSize,
		}
	}
	return result, nil
}

type OkxSwapProvider struct {
	repo *database.OkxSwapSymbolRepo
}

func NewOkxSwapProvider(repo *database.OkxSwapSymbolRepo) *OkxSwapProvider {
	return &OkxSwapProvider{repo: repo}
}

func (p *OkxSwapProvider) GetActive(ctx context.Context) ([]SymbolResponse, error) {
	symbols, err := p.repo.GetActive(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]SymbolResponse, len(symbols))
	for i, s := range symbols {
		result[i] = SymbolResponse{
			Symbol:     s.Symbol,
			Status:     s.Status,
			BaseAsset:  s.BaseAsset,
			TickSize:   s.TickSize,
			Multiplier: s.Multiplier,
		}
	}
	return result, nil
}

type HyperliquidFuturesProvider struct {
	repo *database.HyperliquidFuturesSymbolRepo
}

func NewHyperliquidFuturesProvider(repo *database.HyperliquidFuturesSymbolRepo) *HyperliquidFuturesProvider {
	return &HyperliquidFuturesProvider{repo: repo}
}

func (p *HyperliquidFuturesProvider) GetActive(ctx context.Context) ([]SymbolResponse, error) {
	symbols, err := p.repo.GetActive(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]SymbolResponse, len(symbols))
	for i, s := range symbols {
		result[i] = SymbolResponse{
			Symbol:    s.Symbol,
			Status:    s.Status,
			BaseAsset: s.BaseAsset,
			TickSize:  s.TickSize,
		}
	}
	return result, nil
}
