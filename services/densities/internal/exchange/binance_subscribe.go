package exchange

import (
	"time"

	"warden/exchange-clients/binance"
	"warden/exchange-clients/client"
)

func SubscribeBatched(conn *client.WSConn, params []string) error {
	var batch []string
	batchSize := 0
	overhead := len(`{"method":"SUBSCRIBE","params":[],"id":0000000000000}`)

	for _, p := range params {
		entrySize := len(p) + 3
		if len(batch) > 0 {
			entrySize += 1
		}

		if batchSize+entrySize+overhead > 3500 && len(batch) > 0 {
			if err := binance.Subscribe(conn, batch); err != nil {
				return err
			}
			time.Sleep(350 * time.Millisecond)
			batch = batch[:0]
			batchSize = 0
			entrySize = len(p) + 3
		}

		batch = append(batch, p)
		batchSize += entrySize
	}

	if len(batch) > 0 {
		return binance.Subscribe(conn, batch)
	}
	return nil
}
