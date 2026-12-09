// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"sync"
)

// Landings lets one landing per project run at a time (S119): the engines of
// a project share it, and the next landing waits for the one in progress. The
// zero value is ready.
type Landings struct {
	mu    sync.Mutex
	slots map[string]chan struct{}
	wait  map[string]int
}

// defaultLandings is what an engine uses when its Deps carry none, so all
// engines of one process serialize their landings.
var defaultLandings = &Landings{}

func (d Deps) landings() *Landings {
	if d.Landings != nil {
		return d.Landings
	}
	return defaultLandings
}

// Acquire waits for the project's landing slot and returns the function that
// frees it. It gives up when ctx ends.
func (l *Landings) Acquire(ctx context.Context, key string) (release func(), err error) {
	release, _, err = l.AcquireWait(ctx, key, nil)
	return release, err
}

// AcquireWait is Acquire with a callback (S784): onWait, which may be nil, is
// called once, from the caller's goroutine, when the slot is busy and the
// caller is about to block. waited says it was called. It gives up when ctx
// ends, with waited still true when the caller had waited.
func (l *Landings) AcquireWait(ctx context.Context, key string, onWait func()) (release func(), waited bool, err error) {
	l.mu.Lock()
	if l.slots == nil {
		l.slots, l.wait = map[string]chan struct{}{}, map[string]int{}
	}
	slot := l.slots[key]
	if slot == nil {
		slot = make(chan struct{}, 1)
		l.slots[key] = slot
	}
	select {
	case slot <- struct{}{}:
		l.mu.Unlock()
		return func() { <-slot }, false, nil
	default:
	}
	l.wait[key]++
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.wait[key]--
		l.mu.Unlock()
	}()
	if onWait != nil {
		onWait()
	}
	select {
	case slot <- struct{}{}:
		return func() { <-slot }, true, nil
	case <-ctx.Done():
		return nil, true, ctx.Err()
	}
}

// TryAcquire takes the project's landing slot only when it is free (S1644). It
// never waits and never queues as a waiter; ok says the slot is now held, and
// release frees it.
func (l *Landings) TryAcquire(key string) (release func(), ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.slots == nil {
		l.slots, l.wait = map[string]chan struct{}{}, map[string]int{}
	}
	slot := l.slots[key]
	if slot == nil {
		slot = make(chan struct{}, 1)
		l.slots[key] = slot
	}
	select {
	case slot <- struct{}{}:
		return func() { <-slot }, true
	default:
		return nil, false
	}
}

// waiters is how many landings of the project wait for the slot (for tests).
func (l *Landings) waiters(key string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.wait[key]
}
