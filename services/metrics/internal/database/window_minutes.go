package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type WindowMinute struct {
	Symbol      string
	Minute      int64
	VolumeUSD   float64
	BuyUSD      float64
	SellUSD     float64
	TradeCount  int64
	MaxTradeUSD float64
	MaxIsBuy    bool
	Open        float64
	High        float64
	Low         float64
	Close       float64
}

type WindowMinutesRepo struct {
	pool       *pgxpool.Pool
	exchange   string
	marketType string
}

func NewWindowMinutesRepo(pool *pgxpool.Pool, exchange, marketType string) *WindowMinutesRepo {
	return &WindowMinutesRepo{pool: pool, exchange: exchange, marketType: marketType}
}

func (r *WindowMinutesRepo) Save(ctx context.Context, minutes []WindowMinute) error {
	if len(minutes) == 0 {
		return nil
	}

	symbols := make([]string, len(minutes))
	mins := make([]int64, len(minutes))
	volumes, buys, sells := make([]float64, len(minutes)), make([]float64, len(minutes)), make([]float64, len(minutes))
	counts := make([]int64, len(minutes))
	maxTrades := make([]float64, len(minutes))
	maxIsBuy := make([]bool, len(minutes))
	opens, highs := make([]float64, len(minutes)), make([]float64, len(minutes))
	lows, closes := make([]float64, len(minutes)), make([]float64, len(minutes))
	for i, m := range minutes {
		symbols[i], mins[i] = m.Symbol, m.Minute
		volumes[i], buys[i], sells[i] = m.VolumeUSD, m.BuyUSD, m.SellUSD
		counts[i], maxTrades[i], maxIsBuy[i] = m.TradeCount, m.MaxTradeUSD, m.MaxIsBuy
		opens[i], highs[i], lows[i], closes[i] = m.Open, m.High, m.Low, m.Close
	}

	_, err := r.pool.Exec(ctx, `
		INSERT INTO window_minutes (exchange, market_type, symbol, minute, volume_usd, buy_usd, sell_usd,
			trade_count, max_trade_usd, max_is_buy, open, high, low, close)
		SELECT $1, $2, t.symbol, t.minute, t.volume_usd, t.buy_usd, t.sell_usd,
			t.trade_count, t.max_trade_usd, t.max_is_buy, t.open, t.high, t.low, t.close
		FROM unnest($3::text[], $4::bigint[], $5::double precision[], $6::double precision[], $7::double precision[],
			$8::bigint[], $9::double precision[], $10::boolean[], $11::double precision[], $12::double precision[],
			$13::double precision[], $14::double precision[])
			AS t(symbol, minute, volume_usd, buy_usd, sell_usd, trade_count, max_trade_usd, max_is_buy, open, high, low, close)
		ON CONFLICT (exchange, market_type, symbol, minute) DO UPDATE SET
			volume_usd = EXCLUDED.volume_usd,
			buy_usd = EXCLUDED.buy_usd,
			sell_usd = EXCLUDED.sell_usd,
			trade_count = EXCLUDED.trade_count,
			max_trade_usd = EXCLUDED.max_trade_usd,
			max_is_buy = EXCLUDED.max_is_buy,
			open = EXCLUDED.open,
			high = EXCLUDED.high,
			low = EXCLUDED.low,
			close = EXCLUDED.close`,
		r.exchange, r.marketType, symbols, mins, volumes, buys, sells, counts, maxTrades, maxIsBuy, opens, highs, lows, closes)
	return err
}

func (r *WindowMinutesRepo) LoadSince(ctx context.Context, minMinute int64) ([]WindowMinute, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, minute, volume_usd, buy_usd, sell_usd, trade_count, max_trade_usd, max_is_buy,
			open, high, low, close
		FROM window_minutes
		WHERE exchange = $1 AND market_type = $2 AND minute >= $3`,
		r.exchange, r.marketType, minMinute)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []WindowMinute
	for rows.Next() {
		var m WindowMinute
		if err := rows.Scan(&m.Symbol, &m.Minute, &m.VolumeUSD, &m.BuyUSD, &m.SellUSD, &m.TradeCount,
			&m.MaxTradeUSD, &m.MaxIsBuy, &m.Open, &m.High, &m.Low, &m.Close); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *WindowMinutesRepo) Prune(ctx context.Context, minMinute int64) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM window_minutes
		WHERE exchange = $1 AND market_type = $2 AND minute < $3`,
		r.exchange, r.marketType, minMinute)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
