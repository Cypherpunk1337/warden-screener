package orderbook

import (
	"encoding/json"
	"testing"
)

func benchLines(b *testing.B, path string) [][]byte {
	t := &testing.T{}
	return readLines(t, path)
}

func BenchmarkOkxDepthUnmarshal(b *testing.B) {
	lines := benchLines(b, "testdata/okx_swap_books.jsonl")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var msg okxDepthMsg
		_ = json.Unmarshal(lines[i%len(lines)], &msg)
	}
}

func BenchmarkOkxDepthFast(b *testing.B) {
	lines := benchLines(b, "testdata/okx_swap_books.jsonl")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = decodeOkxDepth(lines[i%len(lines)])
	}
}

func BenchmarkKucoinFuturesDepthUnmarshal(b *testing.B) {
	lines := benchLines(b, "testdata/kucoin_futures_level2.jsonl")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var msg kucoinFuturesDepthMsg
		_ = json.Unmarshal(lines[i%len(lines)], &msg)
	}
}

func BenchmarkKucoinFuturesDepthFast(b *testing.B) {
	lines := benchLines(b, "testdata/kucoin_futures_level2.jsonl")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = decodeKucoinFuturesDepth(lines[i%len(lines)])
	}
}

func benchPair[T any](b *testing.B, path string, decode func([]byte) (T, error)) {
	lines := benchLines(b, path)
	b.Run("unmarshal", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			var msg T
			_ = json.Unmarshal(lines[i%len(lines)], &msg)
		}
	})
	b.Run("fast", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = decode(lines[i%len(lines)])
		}
	})
}

func BenchmarkBinanceFuturesDepth(b *testing.B) {
	benchPair(b, "testdata/binance_futures_depth.jsonl", decodeBinanceDepth)
}

func BenchmarkBybitLinearDepth(b *testing.B) {
	benchPair(b, "testdata/bybit_linear_orderbook.jsonl", decodeBybitDepth)
}

func BenchmarkBitgetFuturesDepth(b *testing.B) {
	benchPair(b, "testdata/bitget_futures_books.jsonl", decodeBitgetDepth)
}

func BenchmarkGateFuturesDepth(b *testing.B) {
	benchPair(b, "testdata/gate_futures_obu.jsonl", decodeGateDepth)
}

func BenchmarkKucoinSpotDepth(b *testing.B) {
	benchPair(b, "testdata/kucoin_spot_level2.jsonl", decodeKucoinSpotDepth)
}
