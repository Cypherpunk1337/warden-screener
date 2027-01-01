package exchange

import (
	"time"

	"warden/exchange-clients/bybit"
	"warden/exchange-clients/client"
)

func BybitSubscribeBatched(conn *client.WSConn, args []string) error {
	for i := 0; i < len(args); i += 10 {
		end := i + 10
		if end > len(args) {
			end = len(args)
		}
		batch := args[i:end]

		if err := bybit.Subscribe(conn, batch); err != nil {
			return err
		}
		if end < len(args) {
			time.Sleep(100 * time.Millisecond)
		}
	}
	return nil
}
