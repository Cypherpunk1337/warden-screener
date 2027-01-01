package exchange

import (
	"context"
	"time"

	"warden/exchange-clients/bybit"
	"warden/exchange-clients/client"
)

const (
	bybitSubscribeBatchSize  = 10
	bybitSubscribeBatchDelay = 30 * time.Millisecond
)

func BybitSubscribeBatched(ctx context.Context, conn *client.WSConn, topics []string) error {
	for i := 0; i < len(topics); i += bybitSubscribeBatchSize {
		end := i + bybitSubscribeBatchSize
		if end > len(topics) {
			end = len(topics)
		}

		if err := bybit.Subscribe(conn, topics[i:end]); err != nil {
			return err
		}
		if end < len(topics) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(bybitSubscribeBatchDelay):
			}
		}
	}
	return nil
}
