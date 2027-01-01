package stream

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"warden/exchange-clients/client"
	"warden/exchange-clients/okx"

	"warden/services/uptick-detector/internal/detector"
	"warden/services/uptick-detector/internal/exchange"
	"warden/services/uptick-detector/internal/symbols"
)

var okxChannels = []string{"price-limit", "tickers", "books5"}

type OkxStreamManager struct {
	wsURL          string
	symbolsPerConn int
	store          *symbols.Store
	detCfg         detector.Config
	cb             detector.Callbacks

	mu      sync.Mutex
	ctx     context.Context
	started bool
	pending []string
	shards  []*okxShard
}

type okxShard struct {
	mu      sync.Mutex
	symbols map[string]struct{}
	conn    *client.WSConn

	removeCh chan string
}

func NewOkxStreamManager(wsURL string, symbolsPerConn int, store *symbols.Store, detCfg detector.Config, cb detector.Callbacks) *OkxStreamManager {
	return &OkxStreamManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		store:          store,
		detCfg:         detCfg,
		cb:             cb,
	}
}

func subArgs(symbol string) []okx.SubArg {
	args := make([]okx.SubArg, 0, len(okxChannels))
	for _, ch := range okxChannels {
		args = append(args, okx.SubArg{Channel: ch, InstId: symbol})
	}
	return args
}

func (m *OkxStreamManager) Run(ctx context.Context, symbolNames []string) {
	m.mu.Lock()
	m.ctx = ctx
	m.started = true
	all := mergeSymbols(symbolNames, m.pending)
	m.pending = nil

	batches := splitBatches(all, m.symbolsPerConn)
	slog.Info("okx uptick stream starting", "connections", len(batches), "symbols", len(all), "symbols_per_conn", m.symbolsPerConn)

	m.shards = make([]*okxShard, len(batches))
	for i, batch := range batches {
		sh := &okxShard{
			symbols:  make(map[string]struct{}, len(batch)),
			removeCh: make(chan string, 64),
		}
		for _, s := range batch {
			sh.symbols[s] = struct{}{}
		}
		m.shards[i] = sh
		go m.shardLoop(ctx, sh)
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *OkxStreamManager) AddSymbol(ctx context.Context, symbol string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.started {
		m.pending = mergeSymbols(m.pending, []string{symbol})
		return
	}

	for _, sh := range m.shards {
		sh.mu.Lock()
		if _, ok := sh.symbols[symbol]; ok {
			sh.mu.Unlock()
			return
		}
		sh.mu.Unlock()
	}

	for _, sh := range m.shards {
		sh.mu.Lock()
		if len(sh.symbols) < m.symbolsPerConn {
			sh.symbols[symbol] = struct{}{}
			conn := sh.conn
			sh.mu.Unlock()
			if conn != nil {
				if err := okx.Subscribe(conn, subArgs(symbol)); err != nil {
					slog.Warn("okx subscribe new symbol failed", "symbol", symbol, "error", err)
				}
			}
			return
		}
		sh.mu.Unlock()
	}

	sh := &okxShard{
		symbols:  map[string]struct{}{symbol: {}},
		removeCh: make(chan string, 64),
	}
	m.shards = append(m.shards, sh)
	go m.shardLoop(ctx, sh)
}

func (m *OkxStreamManager) RemoveSymbol(symbol string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i, s := range m.pending {
		if s == symbol {
			m.pending = append(m.pending[:i], m.pending[i+1:]...)
			break
		}
	}

	for _, sh := range m.shards {
		sh.mu.Lock()
		if _, ok := sh.symbols[symbol]; !ok {
			sh.mu.Unlock()
			continue
		}
		delete(sh.symbols, symbol)
		conn := sh.conn
		sh.mu.Unlock()

		select {
		case sh.removeCh <- symbol:
		default:
			slog.Warn("shard remove channel full", "symbol", symbol)
		}
		if conn != nil {
			if err := okx.Unsubscribe(conn, subArgs(symbol)); err != nil {
				slog.Warn("okx unsubscribe symbol failed", "symbol", symbol, "error", err)
			}
		}
		return
	}
}

func (m *OkxStreamManager) shardLoop(ctx context.Context, sh *okxShard) {
	states := make(map[string]*detector.State)
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		if len(m.activeShardSymbols(sh)) == 0 {
			slog.Info("okx uptick shard has no active symbols, stopping")
			return
		}

		start := time.Now()
		err := m.streamShard(ctx, sh, states)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > 10*time.Second {
			backoff = time.Second
		}
		slog.Warn("okx uptick stream disconnected, reconnecting", "symbols", len(sh.snapshot()), "error", err, "backoff", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > 60*time.Second {
			backoff = 60 * time.Second
		}
	}
}

func (m *OkxStreamManager) activeShardSymbols(sh *okxShard) []string {
	active := make(map[string]struct{})
	for _, s := range m.store.GetTrading() {
		active[s] = struct{}{}
	}

	result := make([]string, 0, len(active))
	for _, s := range sh.snapshot() {
		if _, ok := active[s]; ok {
			result = append(result, s)
		}
	}
	return result
}

func (sh *okxShard) snapshot() []string {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	result := make([]string, 0, len(sh.symbols))
	for s := range sh.symbols {
		result = append(result, s)
	}
	return result
}

func (sh *okxShard) setConn(conn *client.WSConn) {
	sh.mu.Lock()
	sh.conn = conn
	sh.mu.Unlock()
}

type wsEnvelope struct {
	Arg struct {
		Channel string `json:"channel"`
		InstId  string `json:"instId"`
	} `json:"arg"`
	Data json.RawMessage `json:"data"`
}

type priceLimitData struct {
	BuyLmt  string `json:"buyLmt"`
	SellLmt string `json:"sellLmt"`
	Enabled bool   `json:"enabled"`
}

type tickerData struct {
	BidPx string `json:"bidPx"`
	AskPx string `json:"askPx"`
}

type books5Data struct {
	Asks [][]string `json:"asks"`
	Bids [][]string `json:"bids"`
}

func (m *OkxStreamManager) streamShard(ctx context.Context, sh *okxShard, states map[string]*detector.State) error {
	connCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	conn, err := client.DialWS(connCtx, m.wsURL)
	if err != nil {
		return err
	}
	defer conn.Close()

	sh.setConn(conn)
	defer sh.setConn(nil)

	okx.StartHeartbeat(connCtx, conn)

	symbolNames := m.activeShardSymbols(sh)
	args := make([]okx.SubArg, 0, len(symbolNames)*len(okxChannels))
	for _, s := range symbolNames {
		args = append(args, subArgs(s)...)
	}
	if err := exchange.OkxSubscribeBatched(conn, args); err != nil {
		return err
	}

	slog.Info("okx uptick stream connected", "symbols", len(symbolNames))

	for {
		for {
			select {
			case symbol := <-sh.removeCh:
				delete(states, symbol)
				continue
			default:
			}
			break
		}

		raw, err := okx.ReadMessage(conn)
		if err != nil {
			return err
		}
		if raw == nil {
			continue
		}

		var env wsEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			slog.Warn("okx message unmarshal failed", "error", err)
			continue
		}
		if env.Arg.InstId == "" || len(env.Data) == 0 {
			continue
		}

		st, ok := states[env.Arg.InstId]
		if !ok {
			sym, found := m.store.Get(env.Arg.InstId)
			if !found || sym.TickSize <= 0 {
				continue
			}
			st = detector.NewState(sym.TickSize, sym.Multiplier)
			states[env.Arg.InstId] = st
		}

		switch env.Arg.Channel {
		case "price-limit":
			var data []priceLimitData
			if err := json.Unmarshal(env.Data, &data); err != nil || len(data) == 0 {
				continue
			}
			st.BuyLmt = parseFloat(data[0].BuyLmt)
			st.SellLmt = parseFloat(data[0].SellLmt)
			st.Enabled = data[0].Enabled
		case "tickers":
			var data []tickerData
			if err := json.Unmarshal(env.Data, &data); err != nil || len(data) == 0 {
				continue
			}
			if px := parseFloat(data[0].BidPx); px > 0 {
				st.Bid = px
			}
			if px := parseFloat(data[0].AskPx); px > 0 {
				st.Ask = px
			}
		case "books5":
			var data []books5Data
			if err := json.Unmarshal(env.Data, &data); err != nil || len(data) == 0 {
				continue
			}
			st.Bid5 = sumNotional(data[0].Bids) * st.Mult
			st.Ask5 = sumNotional(data[0].Asks) * st.Mult
		default:
			continue
		}

		detector.Evaluate(env.Arg.InstId, st, time.Now(), m.detCfg, m.cb)
	}
}

func parseFloat(s string) float64 {
	if s == "" {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

func sumNotional(levels [][]string) float64 {
	var total float64
	for _, lvl := range levels {
		if len(lvl) < 2 {
			continue
		}
		total += parseFloat(lvl[0]) * parseFloat(lvl[1])
	}
	return total
}
