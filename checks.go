package main

import (
	"context"
	"strconv"
	"sync"
	"time"
)

// checks runs device checks (probe) in the background, so adding or editing
// a device answers at once. One check per device and connection settings
// runs at a time; waiters share it.
type checks struct {
	mu      sync.Mutex
	running map[string]*check // camera id -> current check
}

type check struct {
	conn string        // connection settings it was started with
	done chan struct{} // closed when finished
}

// connKey identifies what a check depends on: if any of it changes, an
// older check's result no longer applies.
func connKey(c Camera) string {
	return c.Host + "|" + strconv.Itoa(c.RTSPPort) + "|" + strconv.Itoa(c.HTTPPort) + "|" + strconv.Itoa(c.SDKPort) + "|" + c.User + "|" + c.PassEnc + "|" + c.ChannelSpec
}

// start begins checking the device unless a check with the same settings is
// already running, and returns a channel closed when it finishes.
func (a *App) startCheck(id string) <-chan struct{} {
	c, ok := a.store.get(id)
	if !ok {
		done := make(chan struct{})
		close(done)
		return done
	}
	key := connKey(c)

	a.checks.mu.Lock()
	if a.checks.running == nil {
		a.checks.running = map[string]*check{}
	}
	if cur := a.checks.running[id]; cur != nil && cur.conn == key {
		a.checks.mu.Unlock()
		return cur.done
	}
	ck := &check{conn: key, done: make(chan struct{})}
	a.checks.running[id] = ck
	a.checks.mu.Unlock()

	go func() {
		defer func() {
			a.checks.mu.Lock()
			if a.checks.running[id] == ck {
				delete(a.checks.running, id)
			}
			a.checks.mu.Unlock()
			close(ck.done)
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		a.probe(ctx, &c)
		// Save only if the device still exists with the same settings: an
		// edit or delete during the check makes this result stale.
		cur, ok := a.store.get(id)
		if !ok || connKey(cur) != key {
			return
		}
		cur.Caps, cur.Channels = c.Caps, c.Channels
		_ = a.store.put(cur)
	}()
	return ck.done
}

func (a *App) checking(id string) bool {
	a.checks.mu.Lock()
	defer a.checks.mu.Unlock()
	return a.checks.running[id] != nil
}
