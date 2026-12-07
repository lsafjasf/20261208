package track

import (
	"strconv"
	"sync/atomic"
	"time"
)

// TimeSource 抽象时钟，便于测试中固定时间。
type TimeSource interface {
	Now() time.Time
	Stamp() string
}

// SystemClock 使用真实墙钟。
type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now().UTC() }

func (SystemClock) Stamp() string {
	return strconv.FormatInt(time.Now().UTC().UnixNano(), 10)
}

// FakeClock 返回单调递增的固定时间，保证版本号可预测。
type FakeClock struct {
	counter atomic.Int64
	base    time.Time
}

func NewFakeClock(base time.Time) *FakeClock {
	return &FakeClock{base: base}
}

func (c *FakeClock) Now() time.Time {
	n := c.counter.Add(1)
	return c.base.Add(time.Duration(n) * time.Second)
}

func (c *FakeClock) Stamp() string {
	return strconv.FormatInt(c.counter.Add(1), 10)
}
