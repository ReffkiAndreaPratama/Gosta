package gosta

import "sync"

// Job is a queued job.
type Job interface{ Handle() }

// FuncJob is a closure job.
type FuncJob struct {
	Name string
	Fn   func()
}

func (j FuncJob) Handle() { j.Fn() }

// Queue.
type Queue struct {
	sync    bool
	mu      sync.Mutex
	pending []Job
	failed  []string
}

// NewQueue returns a queue. sync=true runs immediately.
func NewQueue(sync bool) *Queue { return &Queue{sync: sync} }

// Dispatch dispatches a job.
func (q *Queue) Dispatch(j Job) {
	if q.sync {
		j.Handle()
		return
	}
	q.mu.Lock()
	q.pending = append(q.pending, j)
	q.mu.Unlock()
}

// DispatchFn dispatches a closure job.
func (q *Queue) DispatchFn(name string, fn func()) { q.Dispatch(FuncJob{Name: name, Fn: fn}) }

// Work processes pending jobs. Returns count.
func (q *Queue) Work() int {
	processed := 0
	for {
		q.mu.Lock()
		if len(q.pending) == 0 {
			q.mu.Unlock()
			break
		}
		j := q.pending[len(q.pending)-1]
		q.pending = q.pending[:len(q.pending)-1]
		q.mu.Unlock()
		j.Handle()
		processed++
	}
	return processed
}

// Size returns pending count.
func (q *Queue) Size() int { q.mu.Lock(); defer q.mu.Unlock(); return len(q.pending) }

// Flush clears pending.
func (q *Queue) Flush() { q.mu.Lock(); q.pending = nil; q.mu.Unlock() }

// Failed returns failed names.
func (q *Queue) Failed() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	return append([]string{}, q.failed...)
}
