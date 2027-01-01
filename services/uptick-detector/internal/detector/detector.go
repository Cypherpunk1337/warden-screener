package detector

import (
	"math"
	"time"
)

const (
	StateNormal     = "NORMAL"
	StatePinnedUp   = "PINNED_UP"
	StatePinnedDown = "PINNED_DOWN"
)

const imbCap = 9999.0

type Config struct {
	PinToleranceTicks   float64
	PinBeyondTicks      float64
	PinHold             time.Duration
	ReleaseRetreatTicks float64
	WallGoneImb         float64
	WallGoneMinPeakImb  float64
	WallGoneHold        time.Duration
}

type Event struct {
	Symbol     string
	Direction  string
	Price      float64
	Limit      float64
	GapTicks   float64
	WallUSD    float64
	Imb        float64
	DurationS  float64
	Touches    int
	WallMaxUSD float64
	ImbMax     float64
}

type Callbacks struct {
	OnPinned   func(Event)
	OnWallGone func(Event)
	OnReleased func(Event)
}

type State struct {
	Tick float64
	Mult float64

	BuyLmt  float64
	SellLmt float64
	Enabled bool

	Bid  float64
	Ask  float64
	Bid5 float64
	Ask5 float64

	state         string
	cand          string
	candSince     time.Time
	since         time.Time
	touch         float64
	touches       int
	wallMax       float64
	imbMax        float64
	wallGoneSince time.Time
}

func NewState(tick, mult float64) *State {
	return &State{
		Tick:    tick,
		Mult:    mult,
		Enabled: true,
		state:   StateNormal,
	}
}

func directionOf(state string) string {
	if state == StatePinnedUp {
		return "up"
	}
	return "down"
}

func wallImb(st *State, pinnedState string) (float64, float64) {
	var wall, opp float64
	if pinnedState == StatePinnedUp {
		wall, opp = st.Bid5, st.Ask5
	} else {
		wall, opp = st.Ask5, st.Bid5
	}
	if wall <= 0 {
		return 0, 0
	}
	if opp <= 0 {
		return wall, imbCap
	}
	return wall, math.Min(wall/opp, imbCap)
}

func desiredState(st *State, cfg Config) string {
	if !st.Enabled || st.BuyLmt <= 0 || st.SellLmt <= 0 {
		return StateNormal
	}
	if st.Bid > 0 {
		gap := (st.BuyLmt - st.Bid) / st.Tick
		if gap >= -cfg.PinBeyondTicks && gap <= cfg.PinToleranceTicks {
			return StatePinnedUp
		}
	}
	if st.Ask > 0 {
		gap := (st.Ask - st.SellLmt) / st.Tick
		if gap >= -cfg.PinBeyondTicks && gap <= cfg.PinToleranceTicks {
			return StatePinnedDown
		}
	}
	return StateNormal
}

func NeedsWall(st *State, cfg Config) bool {
	return st.Tick > 0 && (st.state != StateNormal || desiredState(st, cfg) != StateNormal)
}

func Evaluate(symbol string, st *State, now time.Time, cfg Config, cb Callbacks) {
	if st.Tick <= 0 {
		return
	}

	if st.state == StateNormal {
		d := desiredState(st, cfg)
		if d == StateNormal {
			st.cand = ""
			return
		}
		if st.cand != d {
			st.cand = d
			st.candSince = now
			return
		}
		if now.Sub(st.candSince) < cfg.PinHold {
			return
		}
		st.state = d
		st.cand = ""
		st.since = now
		st.touches = 1
		var px, lmt float64
		if d == StatePinnedUp {
			px, lmt = st.Bid, st.BuyLmt
		} else {
			px, lmt = st.Ask, st.SellLmt
		}
		st.touch = lmt
		wall, imb := wallImb(st, d)
		st.wallMax = wall
		st.imbMax = imb
		st.wallGoneSince = time.Time{}
		if cb.OnPinned != nil {
			cb.OnPinned(Event{
				Symbol:    symbol,
				Direction: directionOf(d),
				Price:     px,
				Limit:     lmt,
				GapTicks:  gapTicks(st, d, px, lmt),
				WallUSD:   wall,
				Imb:       imb,
			})
		}
		return
	}

	if !st.Enabled || st.BuyLmt <= 0 || st.SellLmt <= 0 {
		release(symbol, st, now, cb.OnReleased)
		return
	}

	var px, lmt float64
	if st.state == StatePinnedUp {
		px, lmt = st.Bid, st.BuyLmt
	} else {
		px, lmt = st.Ask, st.SellLmt
	}
	if px <= 0 {
		return
	}
	gap := gapTicks(st, st.state, px, lmt)

	wall, imb := wallImb(st, st.state)
	if wall > st.wallMax {
		st.wallMax = wall
	}
	if imb > st.imbMax {
		st.imbMax = imb
	}

	if st.imbMax >= cfg.WallGoneMinPeakImb && (st.Bid5 > 0 || st.Ask5 > 0) && imb < cfg.WallGoneImb {
		if st.wallGoneSince.IsZero() {
			st.wallGoneSince = now
		} else if now.Sub(st.wallGoneSince) >= cfg.WallGoneHold {
			release(symbol, st, now, cb.OnWallGone)
			return
		}
	} else {
		st.wallGoneSince = time.Time{}
	}

	if gap >= -cfg.PinBeyondTicks && gap <= cfg.PinToleranceTicks {
		if math.Abs(lmt-st.touch) > st.Tick/2 {
			st.touches++
		}
		st.touch = lmt
		st.cand = ""
		return
	}

	var retreated bool
	if st.state == StatePinnedUp {
		retreated = px <= st.touch-cfg.ReleaseRetreatTicks*st.Tick
	} else {
		retreated = px >= st.touch+cfg.ReleaseRetreatTicks*st.Tick
	}
	if !retreated {
		st.cand = ""
		return
	}
	if st.cand != StateNormal {
		st.cand = StateNormal
		st.candSince = now
		return
	}
	if now.Sub(st.candSince) < cfg.PinHold {
		return
	}
	release(symbol, st, now, cb.OnReleased)
}

func gapTicks(st *State, pinnedState string, px, lmt float64) float64 {
	if pinnedState == StatePinnedUp {
		return (lmt - px) / st.Tick
	}
	return (px - lmt) / st.Tick
}

func release(symbol string, st *State, now time.Time, emit func(Event)) {
	prev := st.state
	st.state = StateNormal
	st.cand = ""
	st.wallGoneSince = time.Time{}
	if emit == nil {
		return
	}
	var px, lmt, gap float64
	if prev == StatePinnedUp {
		px, lmt = st.Bid, st.BuyLmt
	} else {
		px, lmt = st.Ask, st.SellLmt
	}
	if px > 0 && lmt > 0 {
		gap = gapTicks(st, prev, px, lmt)
	}
	wall, imb := wallImb(st, prev)
	emit(Event{
		Symbol:     symbol,
		Direction:  directionOf(prev),
		Price:      px,
		Limit:      lmt,
		GapTicks:   gap,
		WallUSD:    wall,
		Imb:        imb,
		DurationS:  now.Sub(st.since).Seconds(),
		Touches:    st.touches,
		WallMaxUSD: st.wallMax,
		ImbMax:     st.imbMax,
	})
}
