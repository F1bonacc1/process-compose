package app

import (
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/f1bonacc1/process-compose/src/types"
)

func newTestLimiter(limit int) *startupLimiter {
	return newStartupLimiter("svc", types.NamespaceConfig{MaxConcurrentStartups: limit})
}

// acquireAsync requests a slot from a goroutine. It returns once the request
// is either granted or queued, so that tests control the arrival order, and
// reports the outcome of the request on the returned channel.
func acquireAsync(t *testing.T, l *startupLimiter, name string, abort <-chan struct{}) <-chan func() {
	t.Helper()
	queued := make(chan struct{})
	granted := make(chan func(), 1)
	go func() {
		release, ok := l.acquire(name, abort, func() { close(queued) })
		if !ok {
			close(granted)
			return
		}
		granted <- release
	}()
	select {
	case <-queued:
	case release, ok := <-granted:
		// Granted (or aborted) without queueing: hand the result back.
		res := make(chan func(), 1)
		if ok {
			res <- release
		} else {
			close(res)
		}
		return res
	case <-time.After(5 * time.Second):
		t.Fatalf("%s was neither granted nor queued", name)
	}
	return granted
}

func expectGranted(t *testing.T, name string, res <-chan func()) func() {
	t.Helper()
	select {
	case release, ok := <-res:
		if !ok {
			t.Fatalf("%s was aborted, want it granted", name)
		}
		return release
	case <-time.After(5 * time.Second):
		t.Fatalf("%s was not granted a slot", name)
	}
	return nil
}

func expectWaiting(t *testing.T, name string, res <-chan func()) {
	t.Helper()
	select {
	case _, ok := <-res:
		t.Fatalf("%s left the queue (granted=%v), want it still waiting", name, ok)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestStartupLimiter_NeverExceedsLimit(t *testing.T) {
	const limit, procs = 2, 10
	l := newTestLimiter(limit)
	var starting, peak atomic.Int32
	var wg sync.WaitGroup
	for i := range procs {
		wg.Go(func() {
			release, ok := l.acquire(fmt.Sprintf("p%d", i), nil, nil)
			if !ok {
				t.Errorf("p%d was aborted", i)
				return
			}
			n := starting.Add(1)
			for {
				old := peak.Load()
				if n <= old || peak.CompareAndSwap(old, n) {
					break
				}
			}
			time.Sleep(20 * time.Millisecond)
			starting.Add(-1)
			release()
		})
	}
	wg.Wait()
	if got := peak.Load(); got != limit {
		t.Errorf("peak concurrent startups = %d, want %d", got, limit)
	}
}

func TestStartupLimiter_GrantsInStartOrder(t *testing.T) {
	l := newTestLimiter(1)
	l.setOrder([]string{"a", "b", "c"})
	holder := expectGranted(t, "holder", acquireAsync(t, l, "holder", nil))

	// Queued against the start order; late arrivals not in it go last, in
	// arrival order.
	var mu sync.Mutex
	var got []string
	var wg sync.WaitGroup
	for _, name := range []string{"late1", "c", "b", "late2", "a"} {
		res := acquireAsync(t, l, name, nil)
		wg.Go(func() {
			release := expectGranted(t, name, res)
			mu.Lock()
			got = append(got, name)
			mu.Unlock()
			release()
		})
	}
	holder()
	wg.Wait()
	if want := []string{"a", "b", "c", "late1", "late2"}; !slices.Equal(got, want) {
		t.Errorf("grant order = %v, want %v", got, want)
	}
}

func TestStartupLimiter_AbortWhileQueued(t *testing.T) {
	l := newTestLimiter(1)
	holder := expectGranted(t, "holder", acquireAsync(t, l, "holder", nil))

	abort := make(chan struct{})
	aborted := acquireAsync(t, l, "aborted", abort)
	next := acquireAsync(t, l, "next", nil)
	expectWaiting(t, "aborted", aborted)

	close(abort)
	select {
	case _, ok := <-aborted:
		if ok {
			t.Fatal("aborted request was granted, want it to give up")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("aborted request did not return")
	}
	// The aborted request must not have taken the freed slot with it.
	expectWaiting(t, "next", next)
	holder()
	expectGranted(t, "next", next)()
}

func TestStartupLimiter_AbortedBeforeAcquire(t *testing.T) {
	l := newTestLimiter(1)
	abort := make(chan struct{})
	close(abort)
	if _, ok := l.acquire("stopped", abort, nil); ok {
		t.Fatal("acquire with a closed abort channel was granted, want it refused")
	}
	// The refused request must not hold the only slot.
	expectGranted(t, "next", acquireAsync(t, l, "next", nil))
}

func TestStartupLimiter_ReleaseIsIdempotent(t *testing.T) {
	l := newTestLimiter(1)
	first := expectGranted(t, "first", acquireAsync(t, l, "first", nil))
	second := acquireAsync(t, l, "second", nil)
	first()
	first()
	release := expectGranted(t, "second", second)
	// A double release of first must not have freed a second slot.
	expectWaiting(t, "third", acquireAsync(t, l, "third", nil))
	release()
}
