package explorvizexporter

import (
	"testing"
	"time"
)

func newTestSentEntities(resendInterval time.Duration) (*sentEntities, *time.Time) {
	now := time.Unix(0, 0)
	s := newSentEntities(resendInterval)
	s.now = func() time.Time { return now }
	return s, &now
}

func TestSentEntitiesSendsMessageOncePerInterval(t *testing.T) {
	s, now := newTestSentEntities(time.Minute)

	if !s.markIfDue("a") {
		t.Fatal("first occurrence of a message must be sent")
	}
	if s.markIfDue("a") {
		t.Fatal("repeated message must not be sent again")
	}
	if !s.markIfDue("b") {
		t.Fatal("a different message must be sent")
	}

	*now = now.Add(59 * time.Second)
	if s.markIfDue("a") {
		t.Fatal("message must not be sent again before the interval has passed")
	}

	*now = now.Add(time.Second)
	if !s.markIfDue("a") {
		t.Fatal("message must be sent again once the interval has passed")
	}
	if s.markIfDue("a") {
		t.Fatal("resent message must not be sent again right away")
	}
}

func TestSentEntitiesForgetMakesMessageDue(t *testing.T) {
	s, _ := newTestSentEntities(time.Minute)

	s.markIfDue("a")
	s.forget("a")

	if !s.markIfDue("a") {
		t.Fatal("forgotten message must be sent again")
	}
}

func TestSentEntitiesDisabledWithoutInterval(t *testing.T) {
	s, _ := newTestSentEntities(0)

	for i := 0; i < 2; i++ {
		if !s.markIfDue("a") {
			t.Fatal("every message must be sent if no interval is set")
		}
	}
}

func TestSentEntitiesStaysBounded(t *testing.T) {
	s, now := newTestSentEntities(time.Minute)
	s.maxEntries = 2

	s.markIfDue("a")
	*now = now.Add(30 * time.Second)
	s.markIfDue("b")
	*now = now.Add(30 * time.Second)

	// "a" is due again and makes room, "b" is still remembered.
	if !s.markIfDue("c") {
		t.Fatal("new message must be sent")
	}
	if s.markIfDue("b") {
		t.Fatal("message that is not yet due must still be remembered")
	}

	// Nothing is due, so everything is dropped to make room.
	if !s.markIfDue("d") {
		t.Fatal("new message must be sent")
	}
	if len(s.resendAt) > s.maxEntries {
		t.Fatalf("got %d remembered messages, want at most %d", len(s.resendAt), s.maxEntries)
	}
}
