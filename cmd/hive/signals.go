package main

import (
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// interrupt is Ctrl-C, SIGTERM, or SIGHUP (the terminal closed) while hive
// waits on agents it started. Those run in process groups of their own and
// would go on spending quota after hive exits, so the first signal stops
// them; a second one exits at once.
type interrupt struct {
	mu   sync.Mutex
	stop func()
	hit  bool
	ch   chan os.Signal
}

// catch is registered before anything starts, so a signal while starting is
// not lost either.
func catch() *interrupt {
	i := &interrupt{ch: make(chan os.Signal, 2)}
	signal.Notify(i.ch, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		n := 0
		for range i.ch {
			if n++; n > 1 {
				os.Exit(130)
			}
			i.mu.Lock()
			i.hit = true
			f := i.stop
			i.mu.Unlock()
			if f != nil {
				f()
			}
		}
	}()
	return i
}

// on sets what the first signal stops; when one came already, at once.
func (i *interrupt) on(f func()) {
	i.mu.Lock()
	i.stop = f
	hit := i.hit
	i.mu.Unlock()
	if hit {
		f()
	}
}

func (i *interrupt) done() { signal.Stop(i.ch) }
