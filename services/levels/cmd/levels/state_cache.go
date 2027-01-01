package main

import (
	"sort"
	"sync"

	"warden/services/levels/internal/config"
	"warden/services/levels/internal/database"
)

type stateCache struct {
	mu     sync.Mutex
	levels map[string][]database.Level
	trend  map[string][]database.TrendLine
}

func newStateCache() *stateCache {
	return &stateCache{levels: make(map[string][]database.Level), trend: make(map[string][]database.TrendLine)}
}

func (c *stateCache) levelsFor(symbol, timeframe string) ([]database.Level, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	levels, ok := c.levels[windowKey(symbol, timeframe)]
	return levels, ok
}

func (c *stateCache) setLevels(symbol, timeframe string, levels []database.Level) {
	sort.SliceStable(levels, func(i, j int) bool { return levels[i].LevelTimestamp.After(levels[j].LevelTimestamp) })
	c.mu.Lock()
	defer c.mu.Unlock()
	c.levels[windowKey(symbol, timeframe)] = levels
}

func (c *stateCache) dropLevels(symbol, timeframe string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.levels, windowKey(symbol, timeframe))
}

func (c *stateCache) replaceLevel(symbol, timeframe string, level database.Level) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k := windowKey(symbol, timeframe)
	current, ok := c.levels[k]
	if !ok {
		return
	}
	next := make([]database.Level, len(current))
	copy(next, current)
	for i := range next {
		if next[i].ID == level.ID {
			next[i] = level
			c.levels[k] = next
			return
		}
	}
	delete(c.levels, k)
}

func (c *stateCache) trendFor(symbol, timeframe string) ([]database.TrendLine, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	lines, ok := c.trend[windowKey(symbol, timeframe)]
	return lines, ok
}

func (c *stateCache) setTrend(symbol, timeframe string, lines []database.TrendLine) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.trend[windowKey(symbol, timeframe)] = lines
}

func (c *stateCache) dropTrend(symbol, timeframe string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.trend, windowKey(symbol, timeframe))
}

func (c *stateCache) deleteSymbol(symbol string, tfs []config.Timeframe) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, tf := range tfs {
		delete(c.levels, windowKey(symbol, tf.Interval))
		delete(c.trend, windowKey(symbol, tf.Interval))
	}
}

func groupLevelsByTimeframe(levels []database.Level) map[string][]database.Level {
	result := make(map[string][]database.Level)
	for _, l := range levels {
		result[l.Timeframe] = append(result[l.Timeframe], l)
	}
	return result
}

func groupTrendByTimeframe(lines []database.TrendLine) map[string][]database.TrendLine {
	result := make(map[string][]database.TrendLine)
	for _, l := range lines {
		result[l.Timeframe] = append(result[l.Timeframe], l)
	}
	return result
}
