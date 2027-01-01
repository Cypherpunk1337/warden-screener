package backfill

import (
	"net/http"
	"strconv"
	"time"

	"warden/services/candles/internal/binance"
)

const (
	bitgetCandlesMaxRangeMs = 90 * 24 * 60 * 60 * 1000
	bitgetRateWindow        = time.Second
)

func bitgetRemainThrottle(p *binance.ProxyEntry, headers http.Header) {
	remaining, err := strconv.Atoi(headers.Get("X-Mbx-Used-Remain-Limit"))
	if err != nil || remaining > 1 {
		return
	}
	p.MarkCooldown(time.Now().Add(bitgetRateWindow))
}
