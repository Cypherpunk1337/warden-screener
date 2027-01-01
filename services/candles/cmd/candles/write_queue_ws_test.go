package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"warden/exchange-clients/binance/spot"
	"warden/services/candles/internal/database"
	"warden/services/candles/internal/stream"
)

func TestCandleWriteQueueKeepsBinancePongResponsive(t *testing.T) {
	pong := make(chan string, 1)
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		if _, _, err := conn.ReadMessage(); err != nil {
			t.Error(err)
			return
		}
		conn.SetPongHandler(func(payload string) error {
			pong <- payload
			return nil
		})
		for i := 0; i < 3; i++ {
			payload := fmt.Sprintf(`{"e":"kline","s":"BTCUSDT","k":{"i":"1m","t":%d,"T":%d,"o":"1","h":"2","l":"1","c":"2","v":"3","q":"6","n":1,"Q":"2","x":true}}`, i*60000, (i+1)*60000-1)
			if err := conn.WriteMessage(websocket.TextMessage, []byte(payload)); err != nil {
				t.Error(err)
				return
			}
		}
		if err := conn.WriteControl(websocket.PingMessage, []byte("queue-probe"), time.Now().Add(time.Second)); err != nil {
			t.Error(err)
			return
		}
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	release := make(chan struct{})
	started := make(chan struct{})
	var once sync.Once
	var processed []int64
	q := newCandleWriteQueue(1, 4, 0, func(jobs []candleWriteJob) {
		for _, job := range jobs {
			once.Do(func() { close(started) })
			<-release
			processed = append(processed, job.candle.OpenTime)
		}
	})
	var releaseOnce sync.Once
	defer func() {
		releaseOnce.Do(func() { close(release) })
		q.close()
	}()
	accepted := make(chan error, 1)
	count := 0
	manager := stream.NewBinanceSpotStreamManager("ws"+strings.TrimPrefix(server.URL, "http"), 50, []string{"1m"}, func() []string { return []string{"BTCUSDT"} }, func(update spot.KlineUpdate) error {
		err := q.enqueue(update.Interval, database.Candle{Symbol: update.Symbol, OpenTime: update.Kline.OpenTime})
		if err != nil {
			accepted <- err
			return err
		}
		count++
		if count == 3 {
			accepted <- nil
		}
		return nil
	})
	stopped := make(chan struct{})
	go func() {
		manager.Run(ctx, []string{"BTCUSDT"})
		close(stopped)
	}()
	defer func() { cancel(); <-stopped }()
	select {
	case payload := <-pong:
		if payload != "queue-probe" {
			t.Fatalf("incorrect pong payload: %q", payload)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("blocked database writer prevented pong")
	}
	select {
	case err := <-accepted:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("closed candles did not reach the write queue")
	}
	<-started
	releaseOnce.Do(func() { close(release) })
	q.close()
	if len(processed) != 3 || processed[0] != 0 || processed[1] != 60000 || processed[2] != 120000 {
		t.Fatalf("closed candles were lost or reordered: %v", processed)
	}
}
