package main

import (
	"sync/atomic"
	"time"
)

const wmPulse = 0x8001

type playbackClock struct {
	pending atomic.Bool
	quit    chan struct{}
}

func (c *playbackClock) run(active bool, post func() bool) {
	if active == (c.quit != nil) {
		return
	}
	if !active {
		close(c.quit)
		c.quit = nil
		return
	}
	quit := make(chan struct{})
	c.quit = quit
	go func() {
		timer := time.NewTicker(2 * time.Millisecond)
		defer timer.Stop()
		for {
			select {
			case <-quit:
				return
			case <-timer.C:
				if c.pending.CompareAndSwap(false, true) && !post() {
					c.pending.Store(false)
				}
			}
		}
	}()
}

var clock playbackClock
