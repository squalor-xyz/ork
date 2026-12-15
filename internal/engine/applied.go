// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"sync"
)

type appliedKey struct{}

// WithApplied returns a context that makes Answer and Retry call fn once,
// after the owner's action is durably recorded and before the role or step
// runs again (S237). fn is not called when the action is refused or cannot be
// recorded. It runs with the engine's lock held, so it must not call back into
// the engine except Snapshot.
func WithApplied(ctx context.Context, fn func()) context.Context {
	var once sync.Once
	return context.WithValue(ctx, appliedKey{}, func() { once.Do(fn) })
}

type fixStartedKey struct{}

// WithFixStarted returns a context that makes AnswerFinding call fn when its
// answer moved the run to a fix round (S1881, adj 1169). AnswerFinding does not
// run that round: the caller calls Run. fn runs with the engine's lock held,
// under the same rule as WithApplied's fn.
func WithFixStarted(ctx context.Context, fn func()) context.Context {
	return context.WithValue(ctx, fixStartedKey{}, fn)
}

// fixStarted tells the caller that put WithFixStarted in ctx.
func fixStarted(ctx context.Context) {
	if fn, ok := ctx.Value(fixStartedKey{}).(func()); ok {
		fn()
	}
}

// applied returns the call that WithApplied put in ctx, or a no-op.
func applied(ctx context.Context) func() {
	if fn, ok := ctx.Value(appliedKey{}).(func()); ok {
		return fn
	}
	return func() {}
}
