package main

import (
	"sync"
	"sync/atomic"
	"time"
)

// SlidingWindowLimiter 滑动窗口限速器（纯内存）
type SlidingWindowLimiter struct {
	mu       sync.Mutex
	windows  map[string][]time.Time
	max      int
	window   time.Duration
	stopCh   chan struct{}
	stopOnce sync.Once
	closed   atomic.Bool
}

func NewSlidingWindowLimiter(max int, window time.Duration) *SlidingWindowLimiter {
	l := &SlidingWindowLimiter{
		windows: make(map[string][]time.Time),
		max:     max,
		window:  window,
		stopCh:  make(chan struct{}),
	}
	go l.gcLoop()
	return l
}

func (l *SlidingWindowLimiter) Close() {
	l.stopOnce.Do(func() {
		close(l.stopCh)
		l.closed.Store(true)
	})
}

// Allow 判断 key 是否允许通过，返回 (allowed, remaining, resetAt)
func (l *SlidingWindowLimiter) Allow(key string) (bool, int, time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-l.window)

	times := l.windows[key]
	// 淘汰过期记录
	start := 0
	for start < len(times) && times[start].Before(cutoff) {
		start++
	}
	times = times[start:]

	resetAt := now.Add(l.window)
	if len(times) > 0 {
		resetAt = times[0].Add(l.window)
	}

	if len(times) >= l.max {
		l.windows[key] = times
		return false, 0, resetAt
	}

	times = append(times, now)
	l.windows[key] = times
	return true, l.max - len(times), resetAt
}

// RetryAfter 返回距离可重试的秒数（用于 429 响应）
func (l *SlidingWindowLimiter) RetryAfter(key string) int {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-l.window)
	times := l.windows[key]

	start := 0
	for start < len(times) && times[start].Before(cutoff) {
		start++
	}
	times = times[start:]

	if len(times) == 0 {
		return 0
	}
	earliest := times[0]
	diff := earliest.Add(l.window).Sub(now)
	if diff < 0 {
		return 0
	}
	return int(diff.Seconds()) + 1
}

// Inc 仅增加计数（用于记录错误答题次数），不做是否允许判断
func (l *SlidingWindowLimiter) Inc(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-l.window)
	times := l.windows[key]
	start := 0
	for start < len(times) && times[start].Before(cutoff) {
		start++
	}
	times = append(times[start:], now)
	l.windows[key] = times
}

// Peek 检查 key 当前是否超限，不修改计数器
// 返回 (exceeded, remaining)
func (l *SlidingWindowLimiter) Peek(key string) (exceeded bool, remaining int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-l.window)
	times := l.windows[key]
	start := 0
	for start < len(times) && times[start].Before(cutoff) {
		start++
	}
	count := len(times) - start
	if count >= l.max {
		return true, 0
	}
	return false, l.max - count
}

func (l *SlidingWindowLimiter) gcLoop() {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			l.mu.Lock()
			now := time.Now()
			for key, times := range l.windows {
				cutoff := now.Add(-l.window)
				start := 0
				for start < len(times) && times[start].Before(cutoff) {
					start++
				}
				if start == len(times) {
					delete(l.windows, key)
				} else {
					l.windows[key] = times[start:]
				}
			}
			l.mu.Unlock()
		case <-l.stopCh:
			return
		}
	}
}
