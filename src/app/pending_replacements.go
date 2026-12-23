package app

import "sync"

type pendingReplacement struct {
	announcements int
	settled       chan struct{}
}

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
