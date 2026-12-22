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
	if s.LastPairError() == "" {
		t.Fatal("want pair error when refresh arrives with no phone on file")
	}
}

func TestSetPairStateRetainsCode(t *testing.T) {
	s := &Session{Name: "s1"}
	s.setPairState("ABCD-1234", "")
	if got := s.LastPairCode(); got != "ABCD-1234" {
		t.Fatalf("LastPairCode = %q, want ABCD-1234", got)
	}
	s.setPairState("", "pairing code expired; request a new code")
	if got := s.LastPairCode(); got != "ABCD-1234" {
		t.Fatalf("LastPairCode cleared on error, got %q", got)
	}
	if got := s.LastPairError(); got == "" {
		t.Fatal("want LastPairError set")
	}
}

func TestHandleEventPairCodeRefreshManualSetsError(t *testing.T) {
	s := &Session{Name: "s1", status: StatusScanQR}
	s.setPairState("ABCD-1234", "")
	s.handleEvent(&events.PairCodeRefresh{ForceManualRefresh: true})
	if s.LastPairCode() != "ABCD-1234" {
		t.Fatalf("LastPairCode = %q, want retained", s.LastPairCode())
	}
	if s.LastPairError() == "" {
		t.Fatal("want LastPairError after ForceManualRefresh")
	}
}
