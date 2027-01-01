package exchange

import (
	"time"

	"warden/exchange-clients/client"
	"warden/exchange-clients/gate"
)

func GateSubscribeBatched(conn *client.WSConn, channel string, payload []string) error {
	for i := 0; i < len(payload); i += 10 {
		end := i + 10
		if end > len(payload) {
			end = len(payload)
		}
		batch := payload[i:end]

		if err := gate.Subscribe(conn, channel, batch); err != nil {
			return err
		}
		if end < len(payload) {
			time.Sleep(100 * time.Millisecond)
		}
	}
	return nil
}
