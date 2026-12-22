package wa

import (
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types/events"
)

func TestHandleEventClientOutdatedSetsFailed(t *testing.T) {
	s := &Session{Name: "s1", status: StatusWorking}
	s.setPairState("ABCD-1234", "")
	s.handleEvent(&events.ClientOutdated{})
	if s.Status() != StatusFailed {
		t.Fatalf("status = %s, want FAILED", s.Status())
	}
	if s.LastPairCode() != "" {
		t.Fatalf("pair code survived FAILED, got %q", s.LastPairCode())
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
	if s.LastPairError() != "" {
		t.Fatalf("incomplete attempt should ignore refresh, got %q", s.LastPairError())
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

func TestLoggedOutAndStopClearPairState(t *testing.T) {
	s := &Session{Name: "s1", status: StatusScanQR}
	s.setPairState("ABCD-1234", "stale")
	s.handleEvent(&events.LoggedOut{})
	if s.LastPairCode() != "" || s.LastPairError() != "" {
		t.Fatalf("pair state survived LoggedOut: code=%q err=%q", s.LastPairCode(), s.LastPairError())
	}

	s.setPairState("WXYZ-0000", "again")
	s.Stop()
	if s.LastPairCode() != "" || s.LastPairError() != "" {
		t.Fatalf("pair state survived Stop: code=%q err=%q", s.LastPairCode(), s.LastPairError())
	}
	if s.Status() != StatusStopped {
		t.Fatalf("status = %s, want STOPPED", s.Status())
	}
}

func TestStalePairGenDoesNotApply(t *testing.T) {
	s := &Session{Name: "s1"}
	gen := s.beginPairAttempt("15551234567")
	s.clearPairState()
	if s.applyPairResult(gen, "ABCD-1234", "") {
		t.Fatal("stale generation applied after clearPairState")
	}
	if s.LastPairCode() != "" {
		t.Fatalf("stale refresh restored code %q", s.LastPairCode())
	}
}

func TestPairCodeRefreshIgnoredWhileBusy(t *testing.T) {
	s := &Session{Name: "s1", status: StatusScanQR}
	s.beginPairAttempt("15551234567")
	s.handleEvent(&events.PairCodeRefresh{})
	if s.LastPairError() != "" {
		t.Fatalf("in-flight PairPhone should not record refresh error, got %q", s.LastPairError())
	}
}

func TestBeginPairAttemptClearsPreviousCode(t *testing.T) {
	s := &Session{Name: "s1"}
	s.setPairState("OLD-CODE", "")
	s.beginPairAttempt("15551234567")
	if s.LastPairCode() != "" {
		t.Fatalf("new attempt kept old code %q", s.LastPairCode())
	}
}
