package exchange

import (
	"time"

	"warden/exchange-clients/bitget"
	"warden/exchange-clients/client"
)

func BitgetSubscribeBatched(conn *client.WSConn, args []bitget.Arg) error {
	for i := 0; i < len(args); i += 10 {
		end := i + 10
		if end > len(args) {
			end = len(args)
		}
		batch := args[i:end]

		if err := bitget.Subscribe(conn, batch); err != nil {
			return err
		}
		if end < len(args) {
			time.Sleep(200 * time.Millisecond)
		}
	}
	return nil
}
