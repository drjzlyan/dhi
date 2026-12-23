package runtime

import (
	"context"
	"sync"
)

// turnLock lets an agent run one turn at a time. Unlike a sync.Mutex the
// wait can be given up, so the stop key reaches a queued turn (F-198). The
// zero value is ready to use.
type turnLock struct {
	once sync.Once
	ch   chan struct{}
}

func (l *turnLock) slot() chan struct{} {
	l.once.Do(func() { l.ch = make(chan struct{}, 1) })
	return l.ch
}

func (l *turnLock) Lock()   { l.slot() <- struct{}{} }
func (l *turnLock) Unlock() { <-l.slot() }

// LockContext takes the lock unless ctx ends first.
func (l *turnLock) LockContext(ctx context.Context) error {
	select {
	case l.slot() <- struct{}{}:
		if err := ctx.Err(); err != nil { // both were ready
			l.Unlock()
			return err
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
