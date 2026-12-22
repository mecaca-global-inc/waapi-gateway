package wa

import (
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func wrappedEvent(outer *waE2E.Message) *events.Message {
	return &events.Message{Message: outer, RawMessage: outer}
}

func conversation(text string) *waE2E.Message {
	return &waE2E.Message{Conversation: proto.String(text)}
}

func wrap(apply func(*waE2E.Message)) *waE2E.Message {
	outer := &waE2E.Message{}
	apply(outer)
	return outer
}

func TestMessagePayloadLIDSender(t *testing.T) {
	lid := types.NewJID("112537404182586", types.HiddenUserServer)
	pn := types.NewJID("6281234567890", types.DefaultUserServer)

	e := &events.Message{}
	e.Info.Chat = lid
	e.Info.Sender = lid
	e.Info.SenderAlt = pn
	e.Info.AddressingMode = types.AddressingModeLID

	p := MessagePayload(e)
	if got := p["addressing_mode"]; got != "lid" {
		t.Fatalf("addressing_mode = %v, want lid", got)
	}
	if got := p["sender_alt"]; got != pn.String() {
		t.Fatalf("sender_alt = %v, want %s", got, pn.String())
	}
}

func TestMessagePayloadPNOnlyOmitsSenderAlt(t *testing.T) {
	pn := types.NewJID("6281234567890", types.DefaultUserServer)

	e := &events.Message{}
	e.Info.Chat = pn
	e.Info.Sender = pn
	// no SenderAlt, no AddressingMode

	p := MessagePayload(e)
	if _, ok := p["sender_alt"]; ok {
		t.Fatalf("sender_alt present for PN-only message, want absent")
	}
	if got := p["addressing_mode"]; got != "" {
		t.Fatalf("addressing_mode = %v, want empty", got)
	}
}

func TestMessagePayloadPlainConversation(t *testing.T) {
	e := wrappedEvent(conversation("hello"))
	p := MessagePayload(e)
	if got := p["body"]; got != "hello" {
		t.Fatalf("body = %v, want hello", got)
	}
	if p["has_media"] != false {
		t.Fatalf("has_media = %v, want false", gotBool(p["has_media"]))
	}
	if _, ok := p["is_spoiler"]; ok {
		t.Fatalf("is_spoiler present on unwrapped message")
	}
}

func TestMessagePayloadUnwrapsWrappers(t *testing.T) {
	innerText := "hidden hello"
	innerMedia := &waE2E.Message{StickerMessage: &waE2E.StickerMessage{}}

	cases := []struct {
		name  string
		msg   *waE2E.Message
		flag  string
		body  string
		media bool
	}{
		{
			name: "spoiler",
			msg: wrap(func(m *waE2E.Message) {
				m.SpoilerMessage = &waE2E.FutureProofMessage{Message: conversation(innerText)}
			}),
			flag: "is_spoiler",
			body: innerText,
		},
		{
			name: "bot-forwarded",
			msg: wrap(func(m *waE2E.Message) {
				m.BotForwardedMessage = &waE2E.FutureProofMessage{Message: conversation(innerText)}
			}),
			flag: "is_bot_forwarded",
			body: innerText,
		},
		{
			name: "group-mentioned",
			msg: wrap(func(m *waE2E.Message) {
				m.GroupMentionedMessage = &waE2E.FutureProofMessage{Message: conversation(innerText)}
			}),
			flag: "is_group_mentioned",
			body: innerText,
		},
		{
			name: "ephemeral",
			msg: wrap(func(m *waE2E.Message) {
				m.EphemeralMessage = &waE2E.FutureProofMessage{Message: conversation(innerText)}
			}),
			flag: "is_ephemeral",
			body: innerText,
		},
		{
			name: "extended-text inside spoiler",
			msg: wrap(func(m *waE2E.Message) {
				m.SpoilerMessage = &waE2E.FutureProofMessage{Message: &waE2E.Message{
					ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("extended")},
				}}
			}),
			flag: "is_spoiler",
			body: "extended",
		},
		{
			name: "audio-sticker",
			msg: wrap(func(m *waE2E.Message) {
				m.AudioStickerMessage = &waE2E.FutureProofMessage{Message: innerMedia}
			}),
			flag:  "is_audio_sticker",
			media: true,
		},
		{
			name: "lottie-sticker",
			msg: wrap(func(m *waE2E.Message) {
				m.LottieStickerMessage = &waE2E.FutureProofMessage{Message: innerMedia}
			}),
			flag:  "is_lottie_sticker",
			media: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := MessagePayload(wrappedEvent(tc.msg))
			if tc.body != "" {
				if got := p["body"]; got != tc.body {
					t.Fatalf("body = %v, want %s", got, tc.body)
				}
			}
			if got := p["has_media"]; got != tc.media {
				t.Fatalf("has_media = %v, want %v", got, tc.media)
			}
			if tc.flag != "" {
				if got := p[tc.flag]; got != true {
					t.Fatalf("%s = %v, want true", tc.flag, got)
				}
			}
		})
	}
}

func TestMessagePayloadUnwrapsFromMessageWhenRawMissing(t *testing.T) {
	e := &events.Message{
		Message: &waE2E.Message{
			SpoilerMessage: &waE2E.FutureProofMessage{Message: conversation("from message")},
		},
	}
	p := MessagePayload(e)
	if got := p["body"]; got != "from message" {
		t.Fatalf("body = %v, want from message", got)
	}
	if got := p["is_spoiler"]; got != true {
		t.Fatalf("is_spoiler = %v, want true", got)
	}
}

func gotBool(v any) bool {
	b, _ := v.(bool)
	return b
}
