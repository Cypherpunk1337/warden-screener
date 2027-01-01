package exchange

import (
	"time"

	"warden/exchange-clients/client"
	"warden/exchange-clients/okx"
)

func OkxSubscribeBatched(conn *client.WSConn, args []okx.SubArg) error {
	for i := 0; i < len(args); i += 20 {
		end := i + 20
		if end > len(args) {
			end = len(args)
		}
		batch := args[i:end]

		if err := okx.Subscribe(conn, batch); err != nil {
			return err
		}
		if end < len(args) {
			time.Sleep(100 * time.Millisecond)
		}
	}
	return nil
}
