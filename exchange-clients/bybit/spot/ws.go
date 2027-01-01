package spot

import (
	"context"

	"warden/exchange-clients/bybit"
	"warden/exchange-clients/client"
)

func dialAndSubscribe(ctx context.Context, url string, args []string) (*client.WSConn, error) {
	conn, err := bybit.DialAndSubscribe(ctx, url, nil)
	if err != nil {
		return nil, err
	}
	for start := 0; start < len(args); start += 10 {
		end := min(start+10, len(args))
		if err := bybit.Subscribe(conn, args[start:end]); err != nil {
			conn.Close()
			return nil, err
		}
	}
	return conn, nil
}
