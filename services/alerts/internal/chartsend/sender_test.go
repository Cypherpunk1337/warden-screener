package chartsend

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"warden/services/alerts/internal/chartimg"
	"warden/services/alerts/internal/prefs"
	"warden/services/alerts/internal/telegram"
)

type telegramStub struct {
	mu       sync.Mutex
	uploads  int
	byFileID int
	texts    int
	status   int
}

func (s *telegramStub) handler(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.HasSuffix(r.URL.Path, "/sendMessage") {
		s.texts++
		io.WriteString(w, `{"ok":true,"result":{}}`)
		return
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		s.uploads++
		if file, _, err := r.FormFile("photo"); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		} else {
			file.Close()
		}
		if s.status != 0 {
			w.WriteHeader(s.status)
			io.WriteString(w, `{"ok":false,"description":"stub failure"}`)
			return
		}
		io.WriteString(w, `{"ok":true,"result":{"photo":[{"file_id":"small"},{"file_id":"large"}]}}`)
		return
	}
	var body struct {
		Photo string `json:"photo"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	if body.Photo != "large" {
		http.Error(w, `{"ok":false}`, http.StatusBadRequest)
		return
	}
	s.byFileID++
	io.WriteString(w, `{"ok":true,"result":{"photo":[{"file_id":"large"}]}}`)
}

func newTestSender(t *testing.T, stub *telegramStub, fetch fetchFunc) *Sender {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(stub.handler))
	t.Cleanup(server.Close)
	bot := telegram.NewBot(telegram.Config{BaseURL: server.URL, Token: "test"})
	sender, err := New(bot, Config{
		Interval:       "1m",
		Limit:          10,
		FetchTimeout:   time.Second,
		CacheTTL:       time.Minute,
		ErrorCooldown:  time.Minute,
		MaxConcurrency: 2,
	})
	if err != nil {
		t.Fatalf("new sender: %v", err)
	}
	sender.fetch = fetch
	return sender
}

func chartOn(interval string) prefs.ChartPref {
	return prefs.ChartPref{Enabled: true, Interval: interval}
}

func sampleCandles(context.Context, string, string, string, string) ([]chartimg.Candle, error) {
	return []chartimg.Candle{
		{OpenTime: 60_000, Open: 10, High: 12, Low: 9, Close: 11, QuoteVolume: 5},
		{OpenTime: 120_000, Open: 11, High: 13, Low: 10, Close: 12, QuoteVolume: 7},
	}, nil
}

func sampleRequest() Request {
	return Request{Exchange: "binance", Market: "futures", Symbol: "SOLUSDT", Markers: []chartimg.Marker{{Color: chartimg.ColorAlert}}}
}

func TestPhotoUploadsOnceAndReusesFileID(t *testing.T) {
	stub := &telegramStub{}
	photo := newTestSender(t, stub, sampleCandles).Prepare(sampleRequest())

	var wg sync.WaitGroup
	for chatID := int64(1); chatID <= 5; chatID++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := photo.Send(context.Background(), chatID, chartOn(""), "<b>alert</b>"); err != nil {
				t.Errorf("send: %v", err)
			}
		}()
	}
	wg.Wait()

	if stub.uploads != 1 || stub.byFileID != 4 || stub.texts != 0 {
		t.Fatalf("uploads=%d byFileID=%d texts=%d", stub.uploads, stub.byFileID, stub.texts)
	}
}

func TestPhotoKeepsSeparateUploadPerInterval(t *testing.T) {
	stub := &telegramStub{}
	var mu sync.Mutex
	fetched := map[string]int{}
	sender := newTestSender(t, stub, func(ctx context.Context, exchange, market, symbol, interval string) ([]chartimg.Candle, error) {
		mu.Lock()
		fetched[interval]++
		mu.Unlock()
		return sampleCandles(ctx, exchange, market, symbol, interval)
	})
	photo := sender.Prepare(sampleRequest())
	for chatID, interval := range []string{"1m", "15m", "1m", "15m", "", ""} {
		if err := photo.Send(context.Background(), int64(chatID), chartOn(interval), "alert"); err != nil {
			t.Fatalf("send: %v", err)
		}
	}
	if stub.uploads != 2 || stub.byFileID != 4 {
		t.Fatalf("uploads=%d byFileID=%d", stub.uploads, stub.byFileID)
	}
	if fetched["1m"] != 1 || fetched["15m"] != 1 {
		t.Fatalf("fetched = %v", fetched)
	}
}

func TestDisabledChartGoesAsTextWithoutFetch(t *testing.T) {
	stub := &telegramStub{}
	var calls atomic.Int32
	sender := newTestSender(t, stub, func(ctx context.Context, exchange, market, symbol, interval string) ([]chartimg.Candle, error) {
		calls.Add(1)
		return sampleCandles(ctx, exchange, market, symbol, interval)
	})
	if err := sender.Prepare(sampleRequest()).Send(context.Background(), 1, prefs.ChartPref{Interval: "15m"}, "alert"); err != nil {
		t.Fatalf("send: %v", err)
	}
	if calls.Load() != 0 || stub.texts != 1 || stub.uploads != 0 {
		t.Fatalf("fetch calls=%d texts=%d uploads=%d", calls.Load(), stub.texts, stub.uploads)
	}
}

func TestResolveIntervalPriority(t *testing.T) {
	sender := newTestSender(t, &telegramStub{}, sampleCandles)
	tests := []struct{ user, event, want string }{
		{"15m", "5m", "15m"},
		{"", "5m", "5m"},
		{"2d", "", "1m"},
	}
	for _, tt := range tests {
		if got := sender.resolveInterval(tt.user, tt.event); got != tt.want {
			t.Fatalf("resolveInterval(%q, %q) = %q, want %q", tt.user, tt.event, got, tt.want)
		}
	}
}

func TestPhotoFallsBackToTextWhenCandlesFail(t *testing.T) {
	stub := &telegramStub{}
	sender := newTestSender(t, stub, func(context.Context, string, string, string, string) ([]chartimg.Candle, error) {
		return nil, errors.New("exchange down")
	})
	if err := sender.Prepare(sampleRequest()).Send(context.Background(), 1, chartOn(""), "alert"); err != nil {
		t.Fatalf("send: %v", err)
	}
	if stub.uploads != 0 || stub.texts != 1 {
		t.Fatalf("uploads=%d texts=%d", stub.uploads, stub.texts)
	}
}

func TestErrorCooldownSkipsFetch(t *testing.T) {
	stub := &telegramStub{}
	var calls atomic.Int32
	sender := newTestSender(t, stub, func(context.Context, string, string, string, string) ([]chartimg.Candle, error) {
		calls.Add(1)
		return nil, errors.New("rate limited")
	})
	for _, symbol := range []string{"AUSDT", "BUSDT", "CUSDT"} {
		req := sampleRequest()
		req.Symbol = symbol
		if err := sender.Prepare(req).Send(context.Background(), 1, chartOn(""), "alert"); err != nil {
			t.Fatalf("send: %v", err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("fetch calls = %d, want 1", calls.Load())
	}
	if stub.texts != 3 {
		t.Fatalf("texts = %d, want 3", stub.texts)
	}
}

func TestFailedUploadDisablesPhotoForEvent(t *testing.T) {
	stub := &telegramStub{status: http.StatusBadRequest}
	photo := newTestSender(t, stub, sampleCandles).Prepare(sampleRequest())
	for chatID := int64(1); chatID <= 3; chatID++ {
		if err := photo.Send(context.Background(), chatID, chartOn(""), "alert"); err != nil {
			t.Fatalf("send: %v", err)
		}
	}
	if stub.uploads != 1 || stub.texts != 3 {
		t.Fatalf("uploads=%d texts=%d", stub.uploads, stub.texts)
	}
}

func TestForbiddenDoesNotDisablePhoto(t *testing.T) {
	stub := &telegramStub{status: http.StatusForbidden}
	photo := newTestSender(t, stub, sampleCandles).Prepare(sampleRequest())
	if err := photo.Send(context.Background(), 1, chartOn(""), "alert"); !telegram.IsForbidden(err) {
		t.Fatalf("err = %v, want forbidden", err)
	}
	stub.mu.Lock()
	stub.status = 0
	stub.mu.Unlock()
	if err := photo.Send(context.Background(), 2, chartOn(""), "alert"); err != nil {
		t.Fatalf("send: %v", err)
	}
	if stub.uploads != 2 || stub.texts != 0 {
		t.Fatalf("uploads=%d texts=%d", stub.uploads, stub.texts)
	}
}

func TestLongCaptionGoesAsTextWithoutFetch(t *testing.T) {
	stub := &telegramStub{}
	var calls atomic.Int32
	sender := newTestSender(t, stub, func(ctx context.Context, exchange, market, symbol, interval string) ([]chartimg.Candle, error) {
		calls.Add(1)
		return sampleCandles(ctx, exchange, market, symbol, interval)
	})
	if err := sender.Prepare(sampleRequest()).Send(context.Background(), 1, chartOn(""), strings.Repeat("я", captionLimit+1)); err != nil {
		t.Fatalf("send: %v", err)
	}
	if calls.Load() != 0 || stub.texts != 1 {
		t.Fatalf("fetch calls=%d texts=%d", calls.Load(), stub.texts)
	}
}

func TestAlignMarkers(t *testing.T) {
	candles, _ := sampleCandles(context.Background(), "", "", "", "")
	got := alignMarkers([]chartimg.Marker{{OpenTime: 0}, {OpenTime: 61_500}, {OpenTime: 999_000}}, candles, 60_000)
	want := []int64{120_000, 60_000, 120_000}
	for i := range want {
		if got[i].OpenTime != want[i] {
			t.Fatalf("marker %d open time = %d, want %d", i, got[i].OpenTime, want[i])
		}
	}
}

func TestWithPrice(t *testing.T) {
	candles := []chartimg.Candle{
		{OpenTime: 0, Open: 1, High: 1.2, Low: 0.9, Close: 1.1},
		{OpenTime: 60_000, Open: 1.1, High: 1.65, Low: 1.6, Close: 1.678, QuoteVolume: 5},
	}

	same := withPrice(candles, 1.6892, 60_000+30_000, 60_000)
	if got := same[1]; got.Close != 1.6892 || got.High != 1.6892 || got.Low != 1.6 || got.Open != 1.1 || got.QuoteVolume != 5 {
		t.Fatalf("same candle = %+v", got)
	}
	if candles[1].Close != 1.678 {
		t.Fatalf("source candles mutated: %+v", candles[1])
	}

	next := withPrice(candles, 1.5, 120_000+1, 60_000)
	if len(next) != 3 {
		t.Fatalf("len = %d, want 3", len(next))
	}
	if got := next[2]; got.OpenTime != 120_000 || got.Open != 1.678 || got.High != 1.678 || got.Low != 1.5 || got.Close != 1.5 {
		t.Fatalf("new candle = %+v", got)
	}

	if old := withPrice(candles, 1.5, 59_999, 60_000); old[1].Close != 1.678 || len(old) != 2 {
		t.Fatalf("older event changed candles: %+v", old)
	}
	if none := withPrice(candles, 0, 90_000, 60_000); none[1].Close != 1.678 {
		t.Fatalf("zero price changed candles: %+v", none[1])
	}
}
