package app

import (
	"math"
	"slices"
	"sync"
	"time"

	"github.com/f1bonacc1/process-compose/src/types"
	"github.com/rs/zerolog/log"
)

// startupLimiter caps how many processes of one namespace can be starting at
// the same time (namespaces.<name>.max_concurrent_startups). A process takes a
// slot once its dependencies are met, right before it is launched, and gives
// it back once it stops counting as starting (see holdWhileStarting).
//
// Taking the slot only after the dependencies are met is what keeps the limit
// deadlock free: a process holding a slot never waits on another process.
type startupLimiter struct {
	namespace string
	limit     int
	timeout   time.Duration
	delay     time.Duration

	mu sync.Mutex
	// starting counts the slots in use. While queue is not empty, every slot
	// is in use.
	starting int
	// queue holds the waiting processes, sorted by (rank, seq).
	queue []*startupWaiter
	// order ranks processes by their position in the project start order.
	order map[string]int
	seq   uint64
}

type startupWaiter struct {
	rank int
	seq  uint64
	// granted is closed, under mu, once the waiter owns a slot.
	granted chan struct{}
}

func (w *startupWaiter) before(other *startupWaiter) bool {
	if w.rank != other.rank {
		return w.rank < other.rank
	}
	return w.seq < other.seq
}

func newStartupLimiter(namespace string, cfg types.NamespaceConfig) *startupLimiter {
	// Malformed durations are reported by the loader; fall back to defaults.
	timeout, err := cfg.GetStartupTimeout()
	if err != nil {
		timeout = types.DefaultStartupTimeout
	}
	delay, err := cfg.GetStartupDelay()
	if err != nil {
		delay = 0
	}
	return &startupLimiter{
		namespace: namespace,
		limit:     cfg.MaxConcurrentStartups,
		timeout:   timeout,
		delay:     delay,
	}
}

// setOrder ranks waiting processes by their position in names, the order the
// project starts them in. Processes missing from names wait after the others,
// in arrival order.
func (l *startupLimiter) setOrder(names []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.order = make(map[string]int, len(names))
	for i, name := range names {
		l.order[name] = i
	}
}

// acquire waits for a startup slot for the process called name. onQueued, when
// not nil, is called once if the process has to wait for one. It returns the
// function that frees the slot, which is safe to call more than once, or false
// if abort was closed before a slot was free.
func (l *startupLimiter) acquire(name string, abort <-chan struct{}, onQueued func()) (func(), bool) {
	select {
	case <-abort:
		return nil, false
	default:
	}

	l.mu.Lock()
	if l.starting < l.limit {
		l.starting++
		l.mu.Unlock()
		return l.releaseFunc(), true
	}
	rank, ok := l.order[name]
	if !ok {
		rank = math.MaxInt
	}
	w := &startupWaiter{rank: rank, seq: l.seq, granted: make(chan struct{})}
	l.seq++
	pos := slices.IndexFunc(l.queue, w.before)
	if pos < 0 {
		pos = len(l.queue)
	}
	l.queue = slices.Insert(l.queue, pos, w)
	l.mu.Unlock()

	if onQueued != nil {
		onQueued()
	}

	select {
	case <-w.granted:
		return l.releaseFunc(), true
	case <-abort:
		l.mu.Lock()
		defer l.mu.Unlock()
		select {
		case <-w.granted:
			// Granted in the meantime: pass the slot on.
			l.starting--
			l.grantLocked()
		default:
			l.queue = slices.DeleteFunc(l.queue, func(q *startupWaiter) bool { return q == w })
		}
		return nil, false
	}
}

func (l *startupLimiter) releaseFunc() func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			l.starting--
			l.grantLocked()
		})
	}
}

// grantLocked hands free slots to the head of the queue. The caller must hold
// mu.
func (l *startupLimiter) grantLocked() {
	for l.starting < l.limit && len(l.queue) > 0 {
		w := l.queue[0]
		l.queue = l.queue[1:]
		l.starting++
		close(w.granted)
	}
}

// holdWhileStarting calls release once proc stops counting as starting, which
// is the first of:
//   - it becomes ready, for a process with a readiness signal
//   - the startup delay passes, for a process without one
//   - it ends, or is stopped or restarted
//   - the startup timeout passes; the process keeps running
func (l *startupLimiter) holdWhileStarting(proc *Process, release func()) {
	name := proc.getName()
	hasSignal := proc.procConf.HasReadinessSignal()
	go func() {
		defer release()
		timeout := time.NewTimer(l.timeout)
		defer timeout.Stop()
		var delayed <-chan time.Time
		if !hasSignal {
			delay := time.NewTimer(l.delay)
			defer delay.Stop()
			delayed = delay.C
		}
		for {
			ready, final, changed := proc.readiness()
			if ready || final {
				return
			}
			select {
			case <-changed:
			case <-delayed:
				return
			case <-proc.procDoneChan:
				return
			case <-proc.procRunCtx.Done():
				return
			case <-timeout.C:
				log.Warn().Msgf("Process %s is not ready after %v, it no longer counts as starting in namespace %s",
					name, l.timeout, l.namespace)
				return
			}
		}
	}()
}
