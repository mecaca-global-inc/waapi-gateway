package wa

import (
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
)

// unwrapMessage peels whatsmeow wrappers (spoiler, bot-forwarded, group-mentioned,
// audio-sticker, ephemeral, view-once, edited, …) so webhook payloads see the
// inner conversation/media. Prefers RawMessage so HEAD unwrap rules apply even
// when the event was already partially unwrapped.
func unwrapMessage(e *events.Message) *waE2E.Message {
	if e == nil {
		return nil
	}
	raw := e.RawMessage
	if raw == nil {
		raw = e.Message
	}
	if raw == nil {
		return nil
	}
	if inner := events.UnwrapMessage(raw); inner != nil {
		return inner
	}
	return raw
}

func unwrapFlags(e *events.Message) *events.Message {
	if e == nil {
		return &events.Message{}
	}
	raw := e.RawMessage
	if raw == nil {
		raw = e.Message
	}
	return (&events.Message{RawMessage: raw}).UnwrapRaw()
}

func messageBody(msg *waE2E.Message) string {
	if msg == nil {
		return ""
	}
	if t := msg.GetConversation(); t != "" {
		return t
	}
	if msg.ExtendedTextMessage != nil {
		return msg.ExtendedTextMessage.GetText()
	}
	return ""
}

func MessagePayload(e *events.Message) map[string]any {
	msg := unwrapMessage(e)
	payload := map[string]any{
		"id":              e.Info.ID,
		"chat":            e.Info.Chat.String(),
		"sender":          e.Info.Sender.String(),
		"addressing_mode": string(e.Info.AddressingMode),
		"from_me":         e.Info.IsFromMe,
		"timestamp":       e.Info.Timestamp.Unix(),
		"push_name":       e.Info.PushName,
		"body":            messageBody(msg),
		"has_media":       hasMedia(msg),
	}
	// sender_alt carries the phone-number JID when the sender is LID-addressed (and vice versa).
	if !e.Info.SenderAlt.IsEmpty() {
		payload["sender_alt"] = e.Info.SenderAlt.String()
	}
	flags := unwrapFlags(e)
	if flags.IsSpoiler {
		payload["is_spoiler"] = true
	}
	if flags.IsBotForwarded {
		payload["is_bot_forwarded"] = true
	}
	if flags.IsGroupMentioned {
		payload["is_group_mentioned"] = true
	}
	if flags.IsAudioSticker {
		payload["is_audio_sticker"] = true
	}
	if flags.IsLottieSticker {
		payload["is_lottie_sticker"] = true
	}
	if flags.IsEphemeral {
		payload["is_ephemeral"] = true
	}
	if flags.IsViewOnce {
		payload["is_view_once"] = true
	}
	if flags.IsDocumentWithCaption {
		payload["is_document_with_caption"] = true
	}
	if flags.IsEdit {
		payload["is_edit"] = true
	}
	if flags.IsBotInvoke {
		payload["is_bot_invoke"] = true
	}
	return payload
}

func hasMedia(msg *waE2E.Message) bool {
	if msg == nil {
		return false
	}
	return msg.ImageMessage != nil ||
		msg.VideoMessage != nil ||
		msg.AudioMessage != nil ||
		msg.DocumentMessage != nil ||
		msg.StickerMessage != nil
}

func ReceiptPayload(e *events.Receipt) map[string]any {
	payload := map[string]any{
		"chat":            e.Chat.String(),
		"sender":          e.Sender.String(),
		"addressing_mode": string(e.AddressingMode),
		"type":            string(e.Type),
		"message_ids":     e.MessageIDs,
		"timestamp":       e.Timestamp.Unix(),
	}
	if !e.SenderAlt.IsEmpty() {
		payload["sender_alt"] = e.SenderAlt.String()
	}
	return payload
}
