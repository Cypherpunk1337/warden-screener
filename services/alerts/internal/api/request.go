package api

import (
	"encoding/json"
	"net/http"
)

type createAlertRequest struct {
	Exchange string  `json:"exchange"`
	Market   string  `json:"market"`
	Symbol   string  `json:"symbol"`
	Price    float64 `json:"price"`
}

type updateAlertRequest struct {
	Price float64 `json:"price"`
}

type createTrendAlertRequest struct {
	Exchange  string  `json:"exchange"`
	Market    string  `json:"market"`
	Symbol    string  `json:"symbol"`
	T1        int64   `json:"t1"`
	P1        float64 `json:"p1"`
	T2        int64   `json:"t2"`
	P2        float64 `json:"p2"`
	Direction string  `json:"direction"`
}

type updateTrendAlertRequest struct {
	T1        int64   `json:"t1"`
	P1        float64 `json:"p1"`
	T2        int64   `json:"t2"`
	P2        float64 `json:"p2"`
	Direction string  `json:"direction"`
}

func decodeJSON(r *http.Request, dst any) error {
	return json.NewDecoder(r.Body).Decode(dst)
}
