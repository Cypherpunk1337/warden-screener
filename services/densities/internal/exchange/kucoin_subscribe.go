package exchange

import (
	"context"

	"warden/exchange-clients/client"
	"warden/exchange-clients/kucoin"
)

func KucoinSubscribePaced(ctx context.Context, conn *client.WSConn, topics []string, pacer *Pacer) error {
	for _, topic := range topics {
		if !pacer.Wait(ctx) {
			return ctx.Err()
		}
		if err := kucoin.Subscribe(conn, topic); err != nil {
			return err
		}
	}
	return nil
}
