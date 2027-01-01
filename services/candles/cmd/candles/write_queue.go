package main

import (
	"errors"
	"fmt"
	"hash/fnv"
	"sync"
	"time"

	"warden/services/candles/internal/database"
)

var errCandleWriteQueueFull = errors.New("candle write queue is full")
var errCandleWriteQueueClosed = errors.New("candle write queue is closed")

type candleWriteJob struct {
	interval string
	candle   database.Candle
}

type candleWriteQueue struct {
	mu     sync.RWMutex
	closed bool
	queues []chan candleWriteJob
	wg     sync.WaitGroup
}

func newCandleWriteQueue(workers, capacity int, batchDelay time.Duration, handle func([]candleWriteJob)) *candleWriteQueue {
	q := &candleWriteQueue{queues: make([]chan candleWriteJob, workers)}
	for i := range q.queues {
		jobs := make(chan candleWriteJob, capacity)
		q.queues[i] = jobs
		q.wg.Add(1)
		go func() {
			defer q.wg.Done()
			for job := range jobs {
				handle(collectCandleBatch(jobs, job, capacity, batchDelay))
			}
		}()
	}
	return q
}

func collectCandleBatch(jobs <-chan candleWriteJob, first candleWriteJob, capacity int, batchDelay time.Duration) []candleWriteJob {
	batch := []candleWriteJob{first}
	if batchDelay <= 0 {
		for len(batch) < capacity {
			select {
			case next, ok := <-jobs:
				if !ok {
					return batch
				}
				batch = append(batch, next)
			default:
				return batch
			}
		}
		return batch
	}
	timer := time.NewTimer(batchDelay)
	defer timer.Stop()
	for len(batch) < capacity {
		select {
		case next, ok := <-jobs:
			if !ok {
				return batch
			}
			batch = append(batch, next)
		case <-timer.C:
			return batch
		}
	}
	return batch
}

func (q *candleWriteQueue) enqueue(interval string, candle database.Candle) error {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if q.closed {
		return errCandleWriteQueueClosed
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(candle.Symbol))
	jobs := q.queues[int(hash.Sum32())%len(q.queues)]
	select {
	case jobs <- candleWriteJob{interval: interval, candle: candle}:
		return nil
	default:
		return fmt.Errorf("%w: symbol=%s interval=%s open_time=%d", errCandleWriteQueueFull, candle.Symbol, interval, candle.OpenTime)
	}
}

func (q *candleWriteQueue) close() {
	q.mu.Lock()
	if !q.closed {
		q.closed = true
		for _, jobs := range q.queues {
			close(jobs)
		}
	}
	q.mu.Unlock()
	q.wg.Wait()
}
