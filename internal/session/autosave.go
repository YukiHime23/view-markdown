package session

import (
	"sync"
	"time"
)

type autoSaver struct {
	mu       sync.Mutex
	debounce time.Duration
	active   bool
	seq      uint64
	closed   bool
	wakeCh   chan struct{}
	doneCh   chan struct{}
	onFire   func()
}

func newAutoSaver(debounce time.Duration, onFire func()) *autoSaver {
	if debounce <= 0 {
		debounce = time.Second
	}
	a := &autoSaver{
		debounce: debounce,
		wakeCh:   make(chan struct{}, 1),
		doneCh:   make(chan struct{}),
		onFire:   onFire,
	}
	go a.loop()
	return a
}

// Reset arms or resets the debounce timer. Never blocks; safe to call under session mutex.
func (a *autoSaver) Reset() {
	if a == nil {
		return
	}
	a.mu.Lock()
	if !a.closed {
		a.active = true
		a.seq++
	}
	a.mu.Unlock()
	a.signal()
}

// Cancel disarms any pending auto-save timer. Never blocks; safe to call under session mutex.
func (a *autoSaver) Cancel() {
	if a == nil {
		return
	}
	a.mu.Lock()
	a.active = false
	a.seq++
	a.mu.Unlock()
	a.signal()
}

// Stop terminates the auto-save goroutine and waits for it to exit.
// Must NOT be called while holding the session mutex if onFire acquires it.
func (a *autoSaver) Stop() {
	if a == nil {
		return
	}
	a.mu.Lock()
	if !a.closed {
		a.closed = true
		a.active = false
		a.seq++
	}
	a.mu.Unlock()
	a.signal()
	<-a.doneCh
}

func (a *autoSaver) signal() {
	select {
	case a.wakeCh <- struct{}{}:
	default:
	}
}

func (a *autoSaver) loop() {
	var timer *time.Timer
	var timerC <-chan time.Time
	var armedSeq uint64

	defer func() {
		if timer != nil {
			timer.Stop()
		}
		close(a.doneCh)
	}()

	stopTimer := func() {
		if timer != nil {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timerC = nil
		}
	}

	for {
		select {
		case <-a.wakeCh:
			a.mu.Lock()
			closed := a.closed
			active := a.active
			seq := a.seq
			a.mu.Unlock()

			if closed {
				return
			}
			if !active {
				stopTimer()
				armedSeq = seq
				continue
			}
			if seq != armedSeq || timerC == nil {
				armedSeq = seq
				if timer == nil {
					timer = time.NewTimer(a.debounce)
				} else {
					stopTimer()
					timer.Reset(a.debounce)
				}
				timerC = timer.C
			}

		case <-timerC:
			timerC = nil

			a.mu.Lock()
			shouldFire := !a.closed && a.active && a.seq == armedSeq
			if shouldFire {
				a.active = false
			}
			closed := a.closed
			a.mu.Unlock()

			if closed {
				return
			}
			if shouldFire && a.onFire != nil {
				a.onFire()
			}
		}
	}
}
