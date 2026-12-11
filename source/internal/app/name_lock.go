package app

import (
	"context"
	"sync"
)

type nameLockEntry struct {
	token chan struct{}
	refs  int
}

type nameLocker struct {
	mu      sync.Mutex
	entries map[string]*nameLockEntry
}

func (l *nameLocker) Lock(ctx context.Context, name string) (func(), error) {
	if ctx == nil {
		return nil, context.Canceled
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	l.mu.Lock()
	if l.entries == nil {
		l.entries = make(map[string]*nameLockEntry)
	}
	entry := l.entries[name]
	if entry == nil {
		entry = &nameLockEntry{token: make(chan struct{}, 1)}
		entry.token <- struct{}{}
		l.entries[name] = entry
	}
	entry.refs++
	l.mu.Unlock()

	select {
	case <-ctx.Done():
		l.release(name, entry)
		return nil, ctx.Err()
	case <-entry.token:
		if err := ctx.Err(); err != nil {
			entry.token <- struct{}{}
			l.release(name, entry)
			return nil, err
		}

		var once sync.Once
		return func() {
			once.Do(func() {
				entry.token <- struct{}{}
				l.release(name, entry)
			})
		}, nil
	}
}

func (l *nameLocker) release(name string, entry *nameLockEntry) {
	l.mu.Lock()
	defer l.mu.Unlock()

	entry.refs--
	if entry.refs == 0 {
		delete(l.entries, name)
	}
}
