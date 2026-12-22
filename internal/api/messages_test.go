package api

import (
	"errors"
	"fmt"
	"testing"

	"github.com/gofiber/fiber/v2"
	"go.mau.fi/whatsmeow"
)

func TestMapSendErrorNil(t *testing.T) {
	if err := mapSendError(nil); err != nil {
		t.Fatalf("nil should map to nil, got %v", err)
	}
}

func TestMapSendErrorRecipientNotOnWhatsApp(t *testing.T) {
	err := mapSendError(whatsmeow.ErrRecipientNotOnWhatsApp)
	var fe *fiber.Error
	if !errors.As(err, &fe) {
		t.Fatalf("want *fiber.Error, got %T %v", err, err)
	}
	if fe.Code != fiber.StatusBadRequest {
		t.Fatalf("status = %d, want %d", fe.Code, fiber.StatusBadRequest)
	}
	if fe.Message != "recipient is not on WhatsApp" {
		t.Fatalf("message = %q", fe.Message)
	}
}

func TestMapSendErrorWrappedRecipientNotOnWhatsApp(t *testing.T) {
	wrapped := fmt.Errorf("%w: no LID found for 15551234567 from server", whatsmeow.ErrRecipientNotOnWhatsApp)
	err := mapSendError(wrapped)
	var fe *fiber.Error
	if !errors.As(err, &fe) {
		t.Fatalf("want *fiber.Error, got %T %v", err, err)
	}
	if fe.Code != fiber.StatusBadRequest {
		t.Fatalf("status = %d, want %d (wrapped %v)", fe.Code, fiber.StatusBadRequest, wrapped)
	}
}

func TestMapSendErrorOtherStays500(t *testing.T) {
	err := mapSendError(whatsmeow.ErrNotLoggedIn)
	var fe *fiber.Error
	if !errors.As(err, &fe) {
		t.Fatalf("want *fiber.Error, got %T %v", err, err)
	}
	if fe.Code != fiber.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", fe.Code, fiber.StatusInternalServerError)
	}
}
