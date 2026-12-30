package traffic

import (
	"log"
	"sync"
	"time"
)

// DefaultInterval is the database flush / enforcement cycle. Connection
// snapshots are sampled more often (see NextSampleInterval) and accumulated
// in memory, because a 5s poll misses short-lived connections.
const DefaultInterval = 5 * time.Second

// Sampling cadence: fast while traffic is flowing so the bytes a connection
// moves after its last snapshot are small, slower while idle to avoid
// needless controller polls. Database writes and enforcement remain on
// DefaultInterval.
const (
	activeSampleInterval = 250 * time.Millisecond
	mediumSampleInterval = 500 * time.Millisecond
	idleSampleInterval   = time.Second
)

// historyCleanupInterval bounds how often the traffic history retention policy
// runs. The first tick after startup runs immediately.
const historyCleanupInterval = 10 * time.Minute

type Scheduler struct {
	collector *Collector
	enforcer  *Enforcer
	notifier  interface{ CheckAndNotify() }
	interval  time.Duration

	lastHistoryCleanup time.Time
	sampleFailing      bool
	sampleErrLoggedAt  time.Time

	stopCh   chan struct{}
	stopOnce sync.Once
	notifyCh chan struct{}
	wg       sync.WaitGroup

	// startOnce guards Start() so the goroutine is launched exactly once even
	// if Start() is invoked multiple times (defensive against caller bugs in
	// container wiring / tests). Stop() stays a one-shot via stopCh.
	startOnce sync.Once
}

func NewScheduler(collector *Collector, enforcer *Enforcer, interval time.Duration) *Scheduler {
	if interval <= 0 {
		interval = DefaultInterval
	}
	return &Scheduler{
		collector: collector,
		enforcer:  enforcer,
		interval:  interval,
		stopCh:    make(chan struct{}),
		notifyCh:  make(chan struct{}, 1),
	}
}

func (s *Scheduler) SetNotifier(n interface{ CheckAndNotify() }) {
	if s != nil {
		s.notifier = n
	}
}

func (s *Scheduler) Start() {
	// Idempotent: subsequent calls are no-ops so accidental double-Start (e.g.
	// from container wiring or tests) does not spawn a second collector loop
	// racing on the same enforcer/collector state.
	s.startOnce.Do(func() {
		s.wg.Add(2)
		go func() {
			defer s.wg.Done()
			defer func() {
				if r := recover(); r != nil {
					log.Printf("traffic: scheduler panic: %v", r)
				}
			}()
			flushTicker := time.NewTicker(s.interval)
			defer flushTicker.Stop()
			s.sample()
			s.flush()
			timer := time.NewTimer(s.nextSampleInterval())
			defer timer.Stop()
			for {
				select {
				case <-timer.C:
					s.sample()
					timer.Reset(s.nextSampleInterval())
				case <-flushTicker.C:
					s.flush()
				case <-s.stopCh:
					return
				}
			}
		}()
		go func() {
			defer s.wg.Done()
			defer func() {
				if r := recover(); r != nil {
					log.Printf("traffic: notifier loop panic: %v", r)
				}
			}()
			for {
				select {
				case <-s.notifyCh:
					s.callNotifier()
				case <-s.stopCh:
					return
				}
			}
		}()
	})
}

func (s *Scheduler) callNotifier() {
	if s.notifier == nil {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			log.Printf("traffic: notifier panic: %v", r)
		}
	}()
	s.notifier.CheckAndNotify()
}

func (s *Scheduler) nextSampleInterval() time.Duration {
	if s.collector == nil {
		return idleSampleInterval
	}
	return s.collector.NextSampleInterval()
}

// sample polls /connections and accumulates per-user deltas in memory.
func (s *Scheduler) sample() {
	if s.collector == nil {
		return
	}
	if err := s.collector.SampleOnce(); err != nil {
		// Sampling can run many times per second; avoid flooding the log while
		// the controller is down.
		now := time.Now()
		if !s.sampleFailing || now.Sub(s.sampleErrLoggedAt) >= time.Minute {
			log.Printf("traffic: collection skipped: %v", err)
			s.sampleErrLoggedAt = now
		}
		s.sampleFailing = true
		return
	}
	if s.sampleFailing {
		log.Printf("traffic: collection recovered")
		s.sampleFailing = false
	}
}

// flush persists accumulated deltas and runs enforcement/notifications.
func (s *Scheduler) flush() {
	if s.collector != nil && s.collector.db != nil &&
		(s.lastHistoryCleanup.IsZero() || time.Since(s.lastHistoryCleanup) >= historyCleanupInterval) {
		s.lastHistoryCleanup = time.Now()
		if _, err := MaybeCleanupHistory(s.collector.db); err != nil {
			log.Printf("traffic: retention cleanup: %v", err)
		}
	}
	if s.collector != nil {
		if err := s.collector.FlushPending(); err != nil {
			log.Printf("traffic: flush failed: %v", err)
			return
		}
		s.collector.EnforceIPLimits()
		if s.collector.db != nil {
			MaybeResetMonthlyTraffic(s.collector.db)
			MaybeApplyUserCycles(s.collector.db)
		}
	}
	if s.enforcer == nil {
		return
	}
	if _, err := s.enforcer.CheckAndEnforce(); err != nil {
		log.Printf("traffic: enforcement check failed: %v", err)
	}
	if s.notifier != nil {
		select {
		case s.notifyCh <- struct{}{}:
		default:
		}
	}
}

func (s *Scheduler) Stop() {
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
	s.wg.Wait()
}
