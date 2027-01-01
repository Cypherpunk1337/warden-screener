package stream

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"sync"
	"testing"
	"time"

	"warden/exchange-clients/bybit"
	"warden/exchange-clients/client"

	"warden/services/uptick-detector/internal/detector"
	"warden/services/uptick-detector/internal/exchange"
	"warden/services/uptick-detector/internal/symbols"
)

type recordedFrame struct {
	shard int
	at    time.Time
	data  []byte
}

func TestRecordBybitTraffic(t *testing.T) {
	dir := os.Getenv("UPTICK_RECORD_DIR")
	if dir == "" {
		t.Skip("UPTICK_RECORD_DIR is required")
	}
	seconds, _ := strconv.Atoi(os.Getenv("UPTICK_RECORD_SECONDS"))
	if seconds <= 0 {
		t.Fatal("UPTICK_RECORD_SECONDS is required")
	}

	resp, err := http.Get("https://api.bybit.com/v5/market/instruments-info?category=linear&limit=1000")
	if err != nil {
		t.Fatal(err)
	}
	var info struct {
		Result struct {
			List []struct {
				Symbol      string `json:"symbol"`
				BaseCoin    string `json:"baseCoin"`
				Status      string `json:"status"`
				SettleCoin  string `json:"settleCoin"`
				PriceFilter struct {
					TickSize string `json:"tickSize"`
				} `json:"priceFilter"`
			} `json:"list"`
		} `json:"result"`
	}
	err = json.NewDecoder(resp.Body).Decode(&info)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	var syms []symbols.Symbol
	for _, s := range info.Result.List {
		if s.Status != "Trading" || s.SettleCoin != "USDT" {
			continue
		}
		tick, _ := strconv.ParseFloat(s.PriceFilter.TickSize, 64)
		syms = append(syms, symbols.Symbol{Symbol: s.Symbol, BaseAsset: s.BaseCoin, Status: s.Status, TickSize: tick, Multiplier: 1})
	}
	instruments, _ := json.Marshal(syms)
	if err := os.WriteFile(filepath.Join(dir, "instruments.json"), instruments, 0o644); err != nil {
		t.Fatal(err)
	}

	names := make([]string, len(syms))
	for i, s := range syms {
		names[i] = s.Symbol
	}
	batches := splitBatches(names, 200)

	f, err := os.Create(filepath.Join(dir, "frames.bin"))
	if err != nil {
		t.Fatal(err)
	}
	w := bufio.NewWriterSize(f, 1<<20)
	var mu sync.Mutex
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	frames := 0
	for shard, batch := range batches {
		wg.Add(1)
		go func(shard int, batch []string) {
			defer wg.Done()
			conn, err := client.DialWS(ctx, "wss://stream.bybit.com/v5/public/linear")
			if err != nil {
				t.Error(err)
				return
			}
			defer conn.Close()
			bybit.StartHeartbeat(ctx, conn)
			topics := make([]string, 0, len(batch)*len(bybitChannels))
			for _, s := range batch {
				topics = append(topics, bybitTopics(s)...)
			}
			go exchange.BybitSubscribeBatched(ctx, conn, topics)
			go func() {
				<-ctx.Done()
				conn.Close()
			}()
			for {
				raw, err := conn.ReadMessage()
				if err != nil {
					return
				}
				now := time.Now()
				var hdr [16]byte
				binary.LittleEndian.PutUint32(hdr[0:4], uint32(shard))
				binary.LittleEndian.PutUint64(hdr[4:12], uint64(now.UnixNano()))
				binary.LittleEndian.PutUint32(hdr[12:16], uint32(len(raw)))
				mu.Lock()
				w.Write(hdr[:])
				w.Write(raw)
				frames++
				mu.Unlock()
			}
		}(shard, batch)
	}
	wg.Wait()
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	t.Logf("recorded %d frames for %d symbols in %d shards", frames, len(syms), len(batches))
}

func loadRecordedTraffic(tb testing.TB) (*symbols.Store, []recordedFrame) {
	tb.Helper()
	dir := os.Getenv("UPTICK_REPLAY_DIR")
	if dir == "" {
		tb.Skip("UPTICK_REPLAY_DIR is required")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "instruments.json"))
	if err != nil {
		tb.Fatal(err)
	}
	var syms []symbols.Symbol
	if err := json.Unmarshal(raw, &syms); err != nil {
		tb.Fatal(err)
	}
	store := symbols.NewStore(symbols.BybitTradingStatus)
	store.Set(syms)

	f, err := os.Open(filepath.Join(dir, "frames.bin"))
	if err != nil {
		tb.Fatal(err)
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	var frames []recordedFrame
	for {
		var hdr [16]byte
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			if err == io.EOF {
				break
			}
			tb.Fatal(err)
		}
		data := make([]byte, binary.LittleEndian.Uint32(hdr[12:16]))
		if _, err := io.ReadFull(r, data); err != nil {
			tb.Fatal(err)
		}
		frames = append(frames, recordedFrame{
			shard: int(binary.LittleEndian.Uint32(hdr[0:4])),
			at:    time.Unix(0, int64(binary.LittleEndian.Uint64(hdr[4:12]))),
			data:  data,
		})
	}
	return store, frames
}

type replayEvent struct {
	kind  string
	event detector.Event
}

type replayRecorder struct {
	events []replayEvent
}

func (r *replayRecorder) callbacks() detector.Callbacks {
	return detector.Callbacks{
		OnPinned:   func(e detector.Event) { r.events = append(r.events, replayEvent{"pinned", e}) },
		OnWallGone: func(e detector.Event) { r.events = append(r.events, replayEvent{"wall_gone", e}) },
		OnReleased: func(e detector.Event) { r.events = append(r.events, replayEvent{"released", e}) },
	}
}

func replayConfigs() map[string]detector.Config {
	return map[string]detector.Config{
		"production":    {PinToleranceTicks: 1, PinBeyondTicks: 5, PinHold: 500 * time.Millisecond, ReleaseRetreatTicks: 3, WallGoneImb: 2, WallGoneMinPeakImb: 5, WallGoneHold: time.Second},
		"always_pinned": {PinToleranceTicks: math.MaxFloat64, PinBeyondTicks: math.MaxFloat64, PinHold: 200 * time.Millisecond, ReleaseRetreatTicks: 3, WallGoneImb: 2, WallGoneMinPeakImb: 5, WallGoneHold: 300 * time.Millisecond},
		"near_limit":    {PinToleranceTicks: 400, PinBeyondTicks: 400, PinHold: 100 * time.Millisecond, ReleaseRetreatTicks: 1, WallGoneImb: 1.2, WallGoneMinPeakImb: 1.5, WallGoneHold: 200 * time.Millisecond},
	}
}

func TestBybitProcessMessageMatchesLegacy(t *testing.T) {
	store, frames := loadRecordedTraffic(t)
	for name, cfg := range replayConfigs() {
		t.Run(name, func(t *testing.T) {
			legacyRec, newRec := &replayRecorder{}, &replayRecorder{}
			legacy := &BybitStreamManager{store: store, detCfg: cfg, cb: legacyRec.callbacks()}
			current := &BybitStreamManager{store: store, detCfg: cfg, cb: newRec.callbacks()}

			shards := map[int]*bybitShard{}
			legacyStates := map[int]map[string]*detector.State{}
			legacyBooks := map[int]map[string]*legacyBybitBook{}
			newStates := map[int]map[string]*detector.State{}
			newBooks := map[int]map[string]*bybitBook{}
			for _, fr := range frames {
				if shards[fr.shard] == nil {
					shards[fr.shard] = &bybitShard{symbols: map[string]struct{}{}, removeCh: make(chan string, 1)}
					legacyStates[fr.shard] = map[string]*detector.State{}
					legacyBooks[fr.shard] = map[string]*legacyBybitBook{}
					newStates[fr.shard] = map[string]*detector.State{}
					newBooks[fr.shard] = map[string]*bybitBook{}
				}
				errLegacy := legacy.legacyProcessMessage(fr.data, fr.at, shards[fr.shard], legacyStates[fr.shard], legacyBooks[fr.shard])
				errNew := current.processMessage(fr.data, fr.at, shards[fr.shard], newStates[fr.shard], newBooks[fr.shard])
				if fmt.Sprint(errLegacy) != fmt.Sprint(errNew) {
					t.Fatalf("error mismatch: legacy=%v new=%v", errLegacy, errNew)
				}
			}
			checkedBooks := 0
			for shard, books := range legacyBooks {
				for symbol, lb := range books {
					nb := newBooks[shard][symbol]
					if nb == nil {
						t.Fatalf("book %s missing", symbol)
					}
					for _, side := range []struct {
						legacy  map[float64]float64
						current []bybitLevel
						desc    bool
					}{{lb.bids, nb.bids, true}, {lb.asks, nb.asks, false}} {
						prices := make([]float64, 0, len(side.legacy))
						for p := range side.legacy {
							prices = append(prices, p)
						}
						sort.Float64s(prices)
						if side.desc {
							slices.Reverse(prices)
						}
						if len(prices) != len(side.current) {
							t.Fatalf("book %s: %d levels legacy, %d new", symbol, len(prices), len(side.current))
						}
						for i, p := range prices {
							if side.current[i].price != p || side.current[i].size != side.legacy[p] {
								t.Fatalf("book %s level %d differs", symbol, i)
							}
						}
					}
					checkedBooks++
				}
			}
			if checkedBooks == 0 {
				t.Fatal("no books built")
			}
			if name != "production" && len(legacyRec.events) == 0 {
				t.Fatal("scenario produced no events")
			}
			if !reflect.DeepEqual(legacyRec.events, newRec.events) {
				n := min(len(legacyRec.events), len(newRec.events))
				for i := 0; i < n; i++ {
					if !reflect.DeepEqual(legacyRec.events[i], newRec.events[i]) {
						t.Fatalf("event %d differs\nlegacy %+v\nnew    %+v", i, legacyRec.events[i], newRec.events[i])
					}
				}
				t.Fatalf("event count legacy %d new %d", len(legacyRec.events), len(newRec.events))
			}
			t.Logf("frames=%d events=%d", len(frames), len(legacyRec.events))
		})
	}
}

func BenchmarkBybitProcessMessage(b *testing.B) {
	store, frames := loadRecordedTraffic(b)
	var total int
	for _, fr := range frames {
		total += len(fr.data)
	}
	cfg := replayConfigs()["production"]
	cb := detector.Callbacks{}
	b.Run("legacy", func(b *testing.B) {
		b.SetBytes(int64(total))
		b.ReportAllocs()
		for b.Loop() {
			m := &BybitStreamManager{store: store, detCfg: cfg, cb: cb}
			sh := &bybitShard{symbols: map[string]struct{}{}, removeCh: make(chan string, 1)}
			states := map[string]*detector.State{}
			books := map[string]*legacyBybitBook{}
			for _, fr := range frames {
				_ = m.legacyProcessMessage(fr.data, fr.at, sh, states, books)
			}
		}
	})
	b.Run("current", func(b *testing.B) {
		b.SetBytes(int64(total))
		b.ReportAllocs()
		for b.Loop() {
			m := &BybitStreamManager{store: store, detCfg: cfg, cb: cb}
			sh := &bybitShard{symbols: map[string]struct{}{}, removeCh: make(chan string, 1)}
			states := map[string]*detector.State{}
			books := map[string]*bybitBook{}
			for _, fr := range frames {
				_ = m.processMessage(fr.data, fr.at, sh, states, books)
			}
		}
	})
}

func TestBybitProcessMessageMatchesLegacyOnMutatedFrames(t *testing.T) {
	store, frames := loadRecordedTraffic(t)
	if len(frames) > 60000 {
		frames = frames[:60000]
	}
	mutations := []func([]byte) []byte{
		func(b []byte) []byte { return b },
		func(b []byte) []byte { return bytes.ReplaceAll(b, []byte(","), []byte(" ,\n")) },
		func(b []byte) []byte { return bytes.Replace(b, []byte(`"topic"`), []byte(`"Topic"`), 1) },
		func(b []byte) []byte {
			return bytes.Replace(b, []byte(`"data":`), []byte(`"Topic":"orderbook.50.BTCUSDT","data":`), 1)
		},
		func(b []byte) []byte {
			return bytes.Replace(b, []byte(`"bid1Price":"`), []byte(`"bid1Price":"\u0031`), 1)
		},
		func(b []byte) []byte { return bytes.Replace(b, []byte(`"b":`), []byte(`"B":`), 1) },
		func(b []byte) []byte { return bytes.Replace(b, []byte(`"bid1Price"`), []byte(`"BID1PRICE"`), 1) },
		func(b []byte) []byte { return bytes.Replace(b, []byte(`"buyLmt":"`), []byte(`"buyLmt":"1`), 1) },
		func(b []byte) []byte { return bytes.Replace(b, []byte(`"data":{`), []byte(`"data":null,"x":{`), 1) },
		func(b []byte) []byte { return bytes.Replace(b, []byte(`"data":`), []byte(`"data":{},"data":`), 1) },
		func(b []byte) []byte { return bytes.Replace(b, []byte(`"b":[`), []byte(`"b":[null,`), 1) },
		func(b []byte) []byte { return bytes.Replace(b, []byte(`"a":[[`), []byte(`"a":[[1,`), 1) },
		func(b []byte) []byte { return bytes.Replace(b, []byte(`"b":[[`), []byte(`"b":[["1"],[`), 1) },
		func(b []byte) []byte { return bytes.Replace(b, []byte(`"b":[[`), []byte(`"b":[["9","1","x"],[`), 1) },
		func(b []byte) []byte { return bytes.Replace(b, []byte(`"b":`), []byte(`"b":[["5","5"]],"b":`), 1) },
		func(b []byte) []byte { return bytes.Replace(b, []byte(`"ts":`), []byte(`"ts":01,"z":`), 1) },
		func(b []byte) []byte { return bytes.Replace(b, []byte(`"type":"`), []byte(`"type":"é`), 1) },
		func(b []byte) []byte { return bytes.Replace(b, []byte(`"type":`), []byte(`"type":7,"q":`), 1) },
		func(b []byte) []byte {
			return bytes.Replace(b, []byte(`{"topic":`), []byte(`{"data":{"b":[]},"topic":`), 1)
		},
		func(b []byte) []byte { return bytes.Replace(b, []byte(`"topic":"`), []byte(`"topic":"x`), 1) },
		func(b []byte) []byte {
			return bytes.Replace(b, []byte(`"topic":"orderbook.50.`), []byte(`"topic":"orderbook`), 1)
		},
		func(b []byte) []byte {
			return bytes.Replace(b, []byte(`"sellLmt":"`), []byte(`"sellLmt":null,"s2":"`), 1)
		},
		func(b []byte) []byte { return bytes.Replace(b, []byte(`"sellLmt":"`), []byte(`"sellLmt":"abc`), 1) },
		func(b []byte) []byte { return append(slices.Clone(b), "  "...) },
		func(b []byte) []byte { return append(slices.Clone(b), 'x') },
		func(b []byte) []byte { return b[:len(b)*2/3] },
	}
	cfg := replayConfigs()["always_pinned"]
	for mi, mutate := range mutations {
		legacyRec, newRec := &replayRecorder{}, &replayRecorder{}
		legacy := &BybitStreamManager{store: store, detCfg: cfg, cb: legacyRec.callbacks()}
		current := &BybitStreamManager{store: store, detCfg: cfg, cb: newRec.callbacks()}
		shL := &bybitShard{symbols: map[string]struct{}{}, removeCh: make(chan string, 1)}
		shN := &bybitShard{symbols: map[string]struct{}{}, removeCh: make(chan string, 1)}
		legacyStates, newStates := map[string]*detector.State{}, map[string]*detector.State{}
		legacyBooks, newBooks := map[string]*legacyBybitBook{}, map[string]*bybitBook{}
		for i, fr := range frames {
			data := fr.data
			if i%7 == mi%7 {
				data = mutate(fr.data)
			}
			errLegacy := legacy.legacyProcessMessage(data, fr.at, shL, legacyStates, legacyBooks)
			errNew := current.processMessage(data, fr.at, shN, newStates, newBooks)
			if fmt.Sprint(errLegacy) != fmt.Sprint(errNew) {
				t.Fatalf("mutation %d frame %d: error mismatch legacy=%v new=%v", mi, i, errLegacy, errNew)
			}
			if idx := bytes.Index(fr.data, []byte(`"topic":"`)); idx >= 0 {
				rest := fr.data[idx+9:]
				if end := bytes.IndexByte(rest, '"'); end > 0 {
					symbol := string(rest[bytes.LastIndexByte(rest[:end], '.')+1 : end])
					ls, ns := legacyStates[symbol], newStates[symbol]
					if ls != nil && ns != nil && (ls.BuyLmt != ns.BuyLmt || ls.SellLmt != ns.SellLmt || ls.Bid != ns.Bid || ls.Ask != ns.Ask) {
						t.Fatalf("mutation %d frame %d: state %s differs\n%s", mi, i, symbol, data)
					}
				}
			}
		}
		if !reflect.DeepEqual(legacyRec.events, newRec.events) {
			t.Fatalf("mutation %d: events differ (legacy %d, new %d)", mi, len(legacyRec.events), len(newRec.events))
		}
		for symbol, ls := range legacyStates {
			ns := newStates[symbol]
			if ns == nil {
				continue
			}
			if ls.BuyLmt != ns.BuyLmt || ls.SellLmt != ns.SellLmt || ls.Bid != ns.Bid || ls.Ask != ns.Ask {
				t.Fatalf("mutation %d: state %s differs", mi, symbol)
			}
		}
		for symbol, lb := range legacyBooks {
			nb := newBooks[symbol]
			if nb == nil {
				if len(lb.bids)+len(lb.asks) == 0 {
					continue
				}
				t.Fatalf("mutation %d: book %s missing", mi, symbol)
			}
			if len(lb.bids) != len(nb.bids) || len(lb.asks) != len(nb.asks) {
				t.Fatalf("mutation %d: book %s size differs", mi, symbol)
			}
			for _, lvl := range nb.bids {
				if lb.bids[lvl.price] != lvl.size {
					t.Fatalf("mutation %d: book %s bid differs", mi, symbol)
				}
			}
			for _, lvl := range nb.asks {
				if lb.asks[lvl.price] != lvl.size {
					t.Fatalf("mutation %d: book %s ask differs", mi, symbol)
				}
			}
		}
	}
}
