package wa

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/rs/zerolog/log"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
)

type Status string

const (
	StatusStopped  Status = "STOPPED"
	StatusStarting Status = "STARTING"
	StatusScanQR   Status = "SCAN_QR"
	StatusWorking  Status = "WORKING"
	StatusFailed   Status = "FAILED"
)

type Session struct {
	Name    string
	Client  *whatsmeow.Client
	device  *store.Device
	manager *Manager

	mu           sync.RWMutex
	status       Status
	lastErr      error
	lastQR       string
	pairPhone    string
	lastPairCode string
	lastPairErr  string
	pairGen      uint64
	pairBusy     bool
	qrCancel     context.CancelFunc
}

func newSession(name string, device *store.Device, mgr *Manager) *Session {
	logger := waLog.Stdout("Client/"+name, "WARN", true)
	client := whatsmeow.NewClient(device, logger)
	s := &Session{
		Name:    name,
		Client:  client,
		device:  device,
		manager: mgr,
		status:  StatusStopped,
	}
	client.AddEventHandler(s.handleEvent)
	return s
}

func (s *Session) Status() Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status
}

func (s *Session) LastQR() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastQR
}

func (s *Session) LastPairCode() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastPairCode
}

func (s *Session) LastPairError() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastPairErr
}

func (s *Session) setPairState(code, errMsg string) {
	s.mu.Lock()
	if code != "" {
		s.lastPairCode = code
	}
	s.lastPairErr = errMsg
	s.mu.Unlock()
}

func (s *Session) beginPairAttempt(phone string) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pairPhone = phone
	s.pairGen++
	s.lastPairErr = ""
	s.lastPairCode = ""
	s.pairBusy = true
	return s.pairGen
}

func (s *Session) applyPairResult(gen uint64, code, errMsg string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if gen != s.pairGen {
		return false
	}
	s.pairBusy = false
	if code != "" {
		s.lastPairCode = code
	}
	s.lastPairErr = errMsg
	return true
}

func (s *Session) notePairError(errMsg string) {
	s.mu.Lock()
	s.pairGen++
	s.pairBusy = false
	s.lastPairErr = errMsg
	s.mu.Unlock()
}

func (s *Session) clearPairState() {
	s.mu.Lock()
	s.lastPairCode = ""
	s.lastPairErr = ""
	s.pairPhone = ""
	s.pairBusy = false
	s.pairGen++
	s.mu.Unlock()
}

func (s *Session) setStatus(st Status, err error) {
	s.mu.Lock()
	s.status = st
	s.lastErr = err
	s.mu.Unlock()
	if s.manager != nil {
		s.manager.notifyStatus(s.Name, st, err)
	}
}

func (s *Session) setQR(code string) {
	s.mu.Lock()
	s.lastQR = code
	s.mu.Unlock()
	if s.manager != nil {
		s.manager.notifyQR(s.Name, code)
	}
}

func (s *Session) Start(ctx context.Context) error {
	if s.Client.IsConnected() {
		return nil
	}
	s.clearPairState()
	s.setStatus(StatusStarting, nil)
	if s.Client.Store.ID == nil {
		qrCtx, cancel := context.WithCancel(context.Background())
		s.mu.Lock()
		s.qrCancel = cancel
		s.mu.Unlock()
		ch, err := s.Client.GetQRChannel(qrCtx)
		if err != nil {
			cancel()
			s.setStatus(StatusFailed, err)
			return fmt.Errorf("get qr channel: %w", err)
		}
		if err := s.Client.Connect(); err != nil {
			cancel()
			s.setStatus(StatusFailed, err)
			return fmt.Errorf("connect: %w", err)
		}
		go s.consumeQR(ch)
	} else {
		if err := s.Client.Connect(); err != nil {
			s.setStatus(StatusFailed, err)
			return fmt.Errorf("connect: %w", err)
		}
	}
	return nil
}

func (s *Session) consumeQR(ch <-chan whatsmeow.QRChannelItem) {
	for ev := range ch {
		switch ev.Event {
		case whatsmeow.QRChannelEventCode:
			s.setStatus(StatusScanQR, nil)
			s.setQR(ev.Code)
		case "success":
			s.setQR("")
		case "timeout", "err-client-outdated", "err-scanned-without-multidevice":
			s.clearPairState()
			s.setStatus(StatusFailed, errors.New(ev.Event))
			return
		case whatsmeow.QRChannelEventError:
			s.clearPairState()
			s.setStatus(StatusFailed, ev.Error)
			return
		}
	}
}

func (s *Session) Stop() {
	s.mu.Lock()
	if s.qrCancel != nil {
		s.qrCancel()
		s.qrCancel = nil
	}
	s.mu.Unlock()
	s.clearPairState()
	if s.Client != nil {
		s.Client.Disconnect()
	}
	s.setStatus(StatusStopped, nil)
}

func (s *Session) Logout(ctx context.Context) error {
	if err := s.Client.Logout(ctx); err != nil {
		return err
	}
	s.setStatus(StatusStopped, nil)
	s.setQR("")
	s.clearPairState()
	return nil
}

func (s *Session) PairPhone(ctx context.Context, phone string) (string, error) {
	if !s.Client.IsConnected() {
		if err := s.Start(ctx); err != nil {
			return "", err
		}
	}
	gen := s.beginPairAttempt(phone)
	code, err := s.Client.PairPhone(ctx, phone, true, whatsmeow.PairClientChrome, "WAAPI Gateway")
	if err != nil {
		s.applyPairResult(gen, "", err.Error())
		return "", err
	}
	s.applyPairResult(gen, code, "")
	return code, nil
}

func (s *Session) handleEvent(evt any) {
	switch e := evt.(type) {
	case *events.Connected:
		s.setStatus(StatusWorking, nil)
		s.setQR("")
		s.clearPairState()
	case *events.PairSuccess:
		log.Info().Str("session", s.Name).Str("jid", e.ID.String()).Msg("pair success")
		s.setStatus(StatusWorking, nil)
		s.clearPairState()
	case *events.LoggedOut:
		s.clearPairState()
		s.setQR("")
		s.setStatus(StatusStopped, nil)
	case *events.Disconnected:
		// Permanent-disconnect events (ban / outdated / stream replaced) set
		// FAILED first; don't clobber that with a reconnect STARTING.
		if st := s.Status(); st != StatusStopped && st != StatusFailed {
			s.setStatus(StatusStarting, nil)
		}
	case *events.PairCodeRefresh:
		s.handlePairCodeRefresh(e)
	case *events.ClientOutdated:
		log.Error().Str("session", s.Name).Msg("whatsapp client outdated; upgrade whatsmeow")
		s.clearPairState()
		s.setStatus(StatusFailed, errors.New("whatsapp client outdated"))
	case *events.TemporaryBan:
		log.Error().
			Str("session", s.Name).
			Int("ban_code", int(e.Code)).
			Dur("expire", e.Expire).
			Msg(e.String())
		s.clearPairState()
		s.setStatus(StatusFailed, errors.New(e.String()))
	case *events.StreamReplaced:
		log.Error().Str("session", s.Name).Msg("whatsapp stream replaced by another connection with the same keys")
		s.clearPairState()
		s.setStatus(StatusFailed, errors.New("whatsapp stream replaced"))
	}
	if s.manager != nil {
		s.manager.dispatchEvent(s.Name, evt)
	}
}

func (s *Session) handlePairCodeRefresh(e *events.PairCodeRefresh) {
	log.Info().
		Str("session", s.Name).
		Bool("force_manual_refresh", e.ForceManualRefresh).
		Msg("pairing code refresh requested")
	if e.ForceManualRefresh {
		log.Warn().Str("session", s.Name).Msg("phone requires a manual pairing-code refresh")
		s.notePairError("pairing code expired; request a new code")
		s.broadcastPairCode(map[string]any{
			"force_manual_refresh": true,
			"error":                "pairing code expired; request a new code",
		})
		return
	}
	s.mu.RLock()
	phone := s.pairPhone
	gen := s.pairGen
	busy := s.pairBusy
	issued := s.lastPairCode
	s.mu.RUnlock()
	if busy || issued == "" {
		log.Debug().
			Str("session", s.Name).
			Bool("busy", busy).
			Msg("ignoring pairing-code refresh for an in-flight or incomplete attempt")
		return
	}
	if phone == "" {
		log.Warn().Str("session", s.Name).Msg("pairing code refresh requested but no phone number on file")
		s.notePairError("pairing code refresh requested but no phone number on file")
		s.broadcastPairCode(map[string]any{
			"force_manual_refresh": false,
			"phone_missing":        true,
			"error":                "pairing code refresh requested but no phone number on file",
		})
		return
	}
	go s.refreshPairCode(phone, gen)
}

func (s *Session) refreshPairCode(phone string, gen uint64) {
	if s.Client == nil {
		if s.applyPairResult(gen, "", "pairing code refresh skipped: client not initialized") {
			s.broadcastPairCode(map[string]any{
				"force_manual_refresh": false,
				"error":                "pairing code refresh skipped: client not initialized",
			})
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	code, err := s.Client.PairPhone(ctx, phone, false, whatsmeow.PairClientChrome, "WAAPI Gateway")
	if err != nil {
		log.Error().Err(err).Str("session", s.Name).Msg("failed to refresh pairing code")
		if s.applyPairResult(gen, "", err.Error()) {
			s.broadcastPairCode(map[string]any{
				"force_manual_refresh": false,
				"error":                err.Error(),
			})
		}
		return
	}
	if !s.applyPairResult(gen, code, "") {
		return
	}
	log.Info().Str("session", s.Name).Msg("pairing code refreshed")
	s.broadcastPairCode(map[string]any{"code": code, "force_manual_refresh": false})
}

func (s *Session) broadcastPairCode(payload map[string]any) {
	if s.manager == nil {
		return
	}
	s.manager.notifyPairCode(s.Name, payload)
}

// Helper to wait until the client is logged in or context cancelled.
func (s *Session) WaitLogin(ctx context.Context) error {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	for {
		if s.Client.IsLoggedIn() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
}
