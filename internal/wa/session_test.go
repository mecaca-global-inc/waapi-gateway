package wa

import (
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types/events"
)

func TestHandleEventClientOutdatedSetsFailed(t *testing.T) {
	s := &Session{Name: "s1", status: StatusWorking}
	s.handleEvent(&events.ClientOutdated{})
	if s.Status() != StatusFailed {
		t.Fatalf("status = %s, want FAILED", s.Status())
	}
}

func TestHandleEventTemporaryBanSetsFailed(t *testing.T) {
	s := &Session{Name: "s1", status: StatusWorking}
	s.handleEvent(&events.TemporaryBan{Code: events.TempBanSentToTooManyPeople, Expire: time.Hour})
	if s.Status() != StatusFailed {
		t.Fatalf("status = %s, want FAILED", s.Status())
	}
}

func TestHandleEventStreamReplacedSetsFailed(t *testing.T) {
	s := &Session{Name: "s1", status: StatusWorking}
	s.handleEvent(&events.StreamReplaced{})
	if s.Status() != StatusFailed {
		t.Fatalf("status = %s, want FAILED", s.Status())
	}
}

func TestHandleEventDisconnectedDoesNotClobberFailed(t *testing.T) {
	s := &Session{Name: "s1", status: StatusFailed}
	s.handleEvent(&events.Disconnected{})
	if s.Status() != StatusFailed {
		t.Fatalf("status = %s, want FAILED to stick after Disconnected", s.Status())
	}
}

func TestHandleEventPairCodeRefreshManualDoesNotPanic(t *testing.T) {
	s := &Session{Name: "s1", status: StatusScanQR}
	s.handleEvent(&events.PairCodeRefresh{ForceManualRefresh: true})
	if s.Status() != StatusScanQR {
		t.Fatalf("status = %s, want SCAN_QR (manual refresh is not a failure)", s.Status())
	}
}

func TestHandleEventPairCodeRefreshWithoutPhoneDoesNotPanic(t *testing.T) {
	s := &Session{Name: "s1", status: StatusScanQR}
	s.handleEvent(&events.PairCodeRefresh{})
	if s.Status() != StatusScanQR {
		t.Fatalf("status = %s, want SCAN_QR", s.Status())
	}
}
