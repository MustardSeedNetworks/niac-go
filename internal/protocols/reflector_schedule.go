package protocols

import (
	"slices"
	"sync"
	"time"
)

const (
	// reflectorPreciseWindow is how far ahead of a reply's deadline the waiter
	// stops trusting a runtime timer. Go's scheduler idles in epoll_wait, whose
	// timeout is whole milliseconds, so on an idle host a timer set for T fires
	// anywhere in (T, T+1ms]; time.AfterFunc left every delayed reply about
	// 0.5 ms late. The waiter sets its timer for the deadline minus this window,
	// so the coarse wake lands before the deadline, then closes the gap with
	// sleepPrecisely.
	reflectorPreciseWindow = 1500 * time.Microsecond

	// reflectorSleepSlice caps one precise sleep so a reply queued meanwhile
	// with an earlier deadline (jitter reorders them) waits at most this long.
	reflectorSleepSlice = 200 * time.Microsecond
)

type pendingReply struct {
	at   time.Time
	send func()
}

// replyQueue holds delayed reflector replies in deadline order. At most one
// goroutine drains it at a time, so the CPU spent waiting does not grow with
// the probe rate.
type replyQueue struct {
	mu       sync.Mutex
	items    []pendingReply
	draining bool
	wake     chan struct{}
}

func newReplyQueue() *replyQueue {
	return &replyQueue{wake: make(chan struct{}, 1)}
}

// add queues send for release at deadline and reports whether the caller must
// start the goroutine that drains the queue.
func (q *replyQueue) add(at time.Time, send func()) bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	index, _ := slices.BinarySearchFunc(q.items, at, func(item pendingReply, at time.Time) int {
		if item.at.After(at) {
			return 1
		}

		return -1
	})
	q.items = slices.Insert(q.items, index, pendingReply{at: at, send: send})

	start := !q.draining
	q.draining = true

	select {
	case q.wake <- struct{}{}:
	default:
	}

	return start
}

// clear drops every reply that is still waiting.
func (q *replyQueue) clear() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.items = nil
}

// next returns the earliest reply once now has reached its deadline. Before
// that it returns how long to wait, and with an empty queue it ends the drain.
func (q *replyQueue) next(now time.Time) (func(), time.Duration, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()

	if len(q.items) == 0 {
		q.draining = false

		return nil, 0, false
	}

	head := q.items[0]
	if wait := head.at.Sub(now); wait > 0 {
		return nil, wait, true
	}

	q.items = slices.Delete(q.items, 0, 1)

	return head.send, 0, true
}

// deferSend releases send after delay. The release is never early.
func (h *UDPHandler) deferSend(delay time.Duration, send func()) {
	at := time.Now().Add(delay)

	h.proxyMu.Lock()
	defer h.proxyMu.Unlock()

	if h.stopped {
		return
	}

	if h.replies.add(at, send) {
		h.proxyWG.Add(1)

		go h.releaseReplies()
	}
}

// releaseReplies sends each queued reply as its deadline arrives and returns
// when the queue is empty or the handler stops.
func (h *UDPHandler) releaseReplies() {
	defer h.proxyWG.Done()

	for h.proxyCtx.Err() == nil {
		send, wait, pending := h.replies.next(time.Now())

		switch {
		case !pending:
			return
		case send != nil:
			send()
		case wait > reflectorPreciseWindow:
			timer := time.NewTimer(wait - reflectorPreciseWindow)

			select {
			case <-timer.C:
			case <-h.replies.wake:
			case <-h.proxyCtx.Done():
			}

			timer.Stop()
		default:
			sleepPrecisely(min(wait, reflectorSleepSlice))
		}
	}
}
