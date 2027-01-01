package hl

import "encoding/json"

type subscribeMsg struct {
	Method       string          `json:"method"`
	Subscription subscriptionDef `json:"subscription"`
}

type subscriptionDef struct {
	Type string `json:"type"`
	User string `json:"user,omitempty"`
	Dex  string `json:"dex,omitempty"`
}

type WsEnvelope struct {
	Channel string          `json:"channel"`
	Data    json.RawMessage `json:"data"`
}

type WsTwapStatesPayload struct {
	Dex    string                  `json:"dex"`
	User   string                  `json:"user"`
	States []WsTwapStateWithNumber `json:"states"`
}

type WsTwapStateWithNumber struct {
	Number int
	State  WsTwapState
}

func (w *WsTwapStateWithNumber) UnmarshalJSON(data []byte) error {
	var raw [2]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if err := json.Unmarshal(raw[0], &w.Number); err != nil {
		return err
	}
	return json.Unmarshal(raw[1], &w.State)
}

type WsTwapState struct {
	Coin        string `json:"coin"`
	User        string `json:"user"`
	Side        string `json:"side"`
	Sz          string `json:"sz"`
	ExecutedSz  string `json:"executedSz"`
	ExecutedNtl string `json:"executedNtl"`
	Minutes     int    `json:"minutes"`
	ReduceOnly  bool   `json:"reduceOnly"`
	Randomize   bool   `json:"randomize"`
	Timestamp   int64  `json:"timestamp"`
}

type WsUserTwapHistoryPayload struct {
	IsSnapshot bool            `json:"isSnapshot,omitempty"`
	User       string          `json:"user"`
	History    []WsTwapHistory `json:"history"`
}

type WsTwapHistory struct {
	State  WsTwapState         `json:"state"`
	Status WsTwapHistoryStatus `json:"status"`
	Time   int64               `json:"time"`
}

type WsTwapHistoryStatus struct {
	Status      string `json:"status"`
	Description string `json:"description"`
}

type WsUserTwapSliceFillsPayload struct {
	IsSnapshot     bool              `json:"isSnapshot,omitempty"`
	User           string            `json:"user"`
	TwapSliceFills []WsTwapSliceFill `json:"twapSliceFills"`
}

type WsTwapSliceFill struct {
	Fill   WsFill `json:"fill"`
	TwapID int64  `json:"twapId"`
}

type WsFill struct {
	Coin          string `json:"coin"`
	Px            string `json:"px"`
	Sz            string `json:"sz"`
	Side          string `json:"side"`
	Time          int64  `json:"time"`
	StartPosition string `json:"startPosition"`
	Dir           string `json:"dir"`
	ClosedPnl     string `json:"closedPnl"`
	Hash          string `json:"hash"`
	Oid           int64  `json:"oid"`
	Crossed       bool   `json:"crossed"`
	Fee           string `json:"fee"`
	Tid           int64  `json:"tid"`
	FeeToken      string `json:"feeToken"`
}
