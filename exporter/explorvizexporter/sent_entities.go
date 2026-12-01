package explorvizexporter

import (
	"sync"
	"time"
)

// Upper bound for the number of remembered messages, to limit memory use
// when telemetry describes an unexpectedly large number of entities.
const maxSentEntities = 100_000

// sentEntities remembers which entity messages were produced recently, so that
// the same message is not produced again for every span, datapoint and log record.
//
// A message is forgotten after the resend interval and then produced once more.
// This way, entities reappear in a landscape that was deleted and created again,
// and in a database that was reset, without the collector having to know of either.
type sentEntities struct {
	mu             sync.Mutex
	resendInterval time.Duration
	maxEntries     int
	now            func() time.Time

	// Maps an encoded message to the time from which it is to be sent again.
	resendAt map[string]time.Time
}

func newSentEntities(resendInterval time.Duration) *sentEntities {
	return &sentEntities{
		resendInterval: resendInterval,
		maxEntries:     maxSentEntities,
		now:            time.Now,
		resendAt:       make(map[string]time.Time),
	}
}

// markIfDue reports whether the given message has to be sent, and if so, remembers it as sent.
// It always reports true if the resend interval is not positive.
func (s *sentEntities) markIfDue(message string) bool {
	if s.resendInterval <= 0 {
		return true
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	if resendAt, ok := s.resendAt[message]; ok && now.Before(resendAt) {
		return false
	}

	if len(s.resendAt) >= s.maxEntries {
		for m, resendAt := range s.resendAt {
			if !now.Before(resendAt) {
				delete(s.resendAt, m)
			}
		}
		if len(s.resendAt) >= s.maxEntries {
			// Sending too often is harmless, so start over instead of tracking which entry is the oldest.
			clear(s.resendAt)
		}
	}

	s.resendAt[message] = now.Add(s.resendInterval)
	return true
}

// forget makes the given message due again. It is to be called when sending it has failed.
func (s *sentEntities) forget(message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.resendAt, message)
}
