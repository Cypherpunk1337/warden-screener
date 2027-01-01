package main

import (
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"warden/services/candles/internal/database"
)

func TestCandleWriteQueueOrderAndDrain(t *testing.T) {
	var mu sync.Mutex
	got := make(map[string][]int64)
	q := newCandleWriteQueue(4, 256, 0, func(jobs []candleWriteJob) {
		for _, job := range jobs {
			mu.Lock()
			got[job.candle.Symbol] = append(got[job.candle.Symbol], job.candle.OpenTime)
			mu.Unlock()
		}
	})
	var producers sync.WaitGroup
	for _, symbol := range []string{"BTC", "ETH", "SOL", "ARB"} {
		producers.Add(1)
		go func() {
			defer producers.Done()
			for i := int64(0); i < 64; i++ {
				interval := "1m"
				if i%2 == 0 {
					interval = "1h"
				}
				if err := q.enqueue(interval, database.Candle{Symbol: symbol, OpenTime: i}); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	producers.Wait()
	q.close()
	want := make([]int64, 64)
	for i := range want {
		want[i] = int64(i)
	}
	for _, symbol := range []string{"BTC", "ETH", "SOL", "ARB"} {
		if !reflect.DeepEqual(got[symbol], want) {
			t.Fatalf("%s: got %v, want %v", symbol, got[symbol], want)
		}
	}
	if err := q.enqueue("1m", database.Candle{Symbol: "BTC"}); !errors.Is(err, errCandleWriteQueueClosed) {
		t.Fatalf("enqueue after close: %v", err)
	}
	q.close()
}

func TestCandleWriteQueueSlowWriterAndOverflow(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	other := make(chan struct{})
	var once sync.Once
	q := newCandleWriteQueue(2, 2, 0, func(jobs []candleWriteJob) {
		for _, job := range jobs {
			if job.candle.Symbol == "A" {
				once.Do(func() { close(started) })
				<-release
			} else {
				close(other)
			}
		}
	})
	defer q.close()
	defer close(release)
	if err := q.enqueue("1m", database.Candle{Symbol: "A"}); err != nil {
		t.Fatal(err)
	}
	<-started
	for i := 0; i < 2; i++ {
		if err := q.enqueue("1m", database.Candle{Symbol: "A"}); err != nil {
			t.Fatal(err)
		}
	}
	result := make(chan error, 1)
	go func() { result <- q.enqueue("1m", database.Candle{Symbol: "A"}) }()
	select {
	case err := <-result:
		if !errors.Is(err, errCandleWriteQueueFull) {
			t.Fatalf("overflow: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("full queue blocked its producer")
	}
	if err := q.enqueue("1m", database.Candle{Symbol: "B"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-other:
	case <-time.After(time.Second):
		t.Fatal("slow writer blocked another worker")
	}
}

func TestCandleWriteQueueConcurrentClose(t *testing.T) {
	q := newCandleWriteQueue(2, 128, 0, func([]candleWriteJob) {})
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				err := q.enqueue("1m", database.Candle{Symbol: "BTC"})
				if err != nil && !errors.Is(err, errCandleWriteQueueFull) && !errors.Is(err, errCandleWriteQueueClosed) {
					t.Error(err)
				}
			}
		}()
	}
	q.close()
	wg.Wait()
}

func TestCandleWriteQueueBatchDelayGroupsBurst(t *testing.T) {
	var mu sync.Mutex
	var batches [][]candleWriteJob
	q := newCandleWriteQueue(1, 1000, 200*time.Millisecond, func(jobs []candleWriteJob) {
		mu.Lock()
		batches = append(batches, jobs)
		mu.Unlock()
	})
	for i := int64(0); i < 300; i++ {
		if err := q.enqueue("1m", database.Candle{Symbol: fmt.Sprintf("S%d", i), OpenTime: i}); err != nil {
			t.Fatal(err)
		}
		if i%100 == 99 {
			time.Sleep(20 * time.Millisecond)
		}
	}
	time.Sleep(400 * time.Millisecond)
	mu.Lock()
	if len(batches) != 1 || len(batches[0]) != 300 {
		sizes := make([]int, len(batches))
		for i, b := range batches {
			sizes[i] = len(b)
		}
		mu.Unlock()
		t.Fatalf("burst within delay must be one batch, got sizes %v", sizes)
	}
	mu.Unlock()

	for i := int64(0); i < 5; i++ {
		if err := q.enqueue("1m", database.Candle{Symbol: "LATE", OpenTime: i}); err != nil {
			t.Fatal(err)
		}
	}
	q.close()
	mu.Lock()
	defer mu.Unlock()
	total := 0
	for _, b := range batches {
		total += len(b)
	}
	if total != 305 {
		t.Fatalf("close must flush pending jobs, got %d of 305", total)
	}
}

func TestCandleWriteQueueBatchDelayRespectsCapacity(t *testing.T) {
	var mu sync.Mutex
	var sizes []int
	q := newCandleWriteQueue(1, 50, time.Second, func(jobs []candleWriteJob) {
		mu.Lock()
		sizes = append(sizes, len(jobs))
		mu.Unlock()
	})
	for i := int64(0); i < 50; i++ {
		if err := q.enqueue("1m", database.Candle{Symbol: "CAP", OpenTime: i}); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(sizes)
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	q.close()
	mu.Lock()
	defer mu.Unlock()
	if len(sizes) == 0 || sizes[0] != 50 {
		t.Fatalf("full batch must flush before delay expires, got %v", sizes)
	}
}
