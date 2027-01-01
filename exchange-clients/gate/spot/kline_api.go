package spot

import (
	"context"
	"fmt"
	"strconv"
)

func (a *API) FetchKlines(ctx context.Context, symbol, interval string, limit int, end *int64) ([]Kline, error) {
	ms := IntervalMs(interval)
	if ms == 0 || limit < 1 || limit > 1000 {
		return nil, fmt.Errorf("invalid Gate candle interval or limit")
	}
	params := map[string]string{"currency_pair": symbol, "interval": interval, "limit": strconv.Itoa(limit)}
	if end != nil {
		delete(params, "limit")
		params["to"] = strconv.FormatInt((*end-1)/1000, 10)
		params["from"] = strconv.FormatInt(((*end-1)/ms-int64(limit-1))*ms/1000, 10)
	}
	data, err := a.get(ctx, a.baseURL+"/spot/candlesticks", params)
	if err != nil {
		return nil, err
	}
	return ParseKlines(data, interval)
}
