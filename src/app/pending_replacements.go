package app

import (
	"sync"

	"github.com/f1bonacc1/process-compose/src/types"
)

type pendingReplacement struct {
	announcements int
	settled       chan struct{}
}

// pendingReplacements tracks the processes that are about to be replaced.
// Announce a name before its old instance is shut down, and settle it only
// after the new one is registered or it's clear there won't be one.
type pendingReplacements struct {
	mutex  sync.Mutex
	byName map[string]*pendingReplacement
}

func (r *pendingReplacements) announce(name string) (settle func()) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if r.byName == nil {
		r.byName = make(map[string]*pendingReplacement)
	}
	pending, ok := r.byName[name]
	if !ok {
		pending = &pendingReplacement{settled: make(chan struct{})}
		r.byName[name] = pending
	}
	pending.announcements++
	return sync.OnceFunc(func() { r.settle(name, pending) })
}

func (r *pendingReplacements) announceAll(processGroups ...map[string]types.ProcessConfig) (settle map[string]func()) {
	settle = make(map[string]func())
	for _, processes := range processGroups {
		for name := range processes {
			settle[name] = r.announce(name)
		}
	}
	return settle
}

func (r *pendingReplacements) settle(name string, pending *pendingReplacement) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	pending.announcements--
	if pending.announcements == 0 {
		delete(r.byName, name)
		close(pending.settled)
	}
}

func (r *pendingReplacements) whenSettled(name string) (settled <-chan struct{}, isPending bool) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	pending, ok := r.byName[name]
	if !ok {
		return nil, false
	}
	return pending.settled, true
}
