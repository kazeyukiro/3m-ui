package user

import (
	"github.com/kazeyukiro/3m-ui/backend/internal/safego"
	"log"
	"sync"
	"time"
)

const credentialDebounce = 400 * time.Millisecond

type credentialSync struct {
	sync.Mutex
	apply             func() error
	timer             *time.Timer
	revision, applied uint64
	running           bool
	retryDelay        time.Duration
	lastError         string
}

type SyncStatus struct {
	Pending bool   `json:"pending"`
	Error   string `json:"error,omitempty"`
}

func (s *Service) SetCredentialsChangedHandler(fn func() error) {
	q := &s.syncState
	q.Lock()
	defer q.Unlock()
	q.apply = fn
	if fn == nil && q.timer != nil {
		q.timer.Stop()
		q.timer = nil
	}
}

func (s *Service) CredentialsSyncStatus() SyncStatus {
	if s == nil {
		return SyncStatus{}
	}
	q := &s.syncState
	q.Lock()
	defer q.Unlock()
	return SyncStatus{Pending: q.applied != q.revision, Error: q.lastError}
}

// A retry is a no-op when the requested revision was already applied.
func (s *Service) RetryCredentialsSync() {
	q := &s.syncState
	q.Lock()
	defer q.Unlock()
	if q.applied != q.revision {
		q.arm(0)
	}
}

func (s *Service) notifyCredentialsChanged() error {
	if s == nil {
		return nil
	}
	q := &s.syncState
	q.Lock()
	defer q.Unlock()
	if q.apply != nil {
		q.revision++
		q.retryDelay = 0
		q.arm(credentialDebounce)
	}
	return nil
}

// arm is called under the mutex. A stopped timer may already be waiting
// for the lock, so check its identity before dispatching a revision.
func (q *credentialSync) arm(delay time.Duration) {
	if q.running || q.apply == nil {
		return
	}
	if q.timer != nil {
		q.timer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		defer safego.Recover("user credential sync")
		q.Lock()
		if q.timer != timer {
			q.Unlock()
			return
		}
		q.timer = nil
		q.running = true
		rev, apply := q.revision, q.apply
		q.Unlock()

		err := safego.Do("mihomo credential sync", apply)
		q.Lock()
		defer q.Unlock()
		q.running = false
		if err == nil {
			q.applied = rev
			q.lastError = ""
			q.retryDelay = 0
		} else {
			log.Printf("warning: Mihomo credential sync revision %d failed: %v", rev, err)
			// Core errors can contain YAML fragments, credentials and local paths.
			q.lastError = "Mihomo configuration sync failed. See panel logs for details."
		}
		switch {
		case q.revision != rev:
			q.arm(credentialDebounce)
		case err != nil:
			q.retryDelay = min(time.Minute, max(time.Second, 2*q.retryDelay))
			q.arm(q.retryDelay)
		}
	})
	q.timer = timer
}
