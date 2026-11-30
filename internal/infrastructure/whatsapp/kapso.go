package whatsapp

import (
	"encoding/json"
	"fmt"
	"strings"
)

// A Kapso webhook of kind "kapso" (payload v2) carries one message per body, or
// several under "data" when buffering is on. It names the phone number the
// message was sent to, not the WhatsApp Business Account, so a channel account
// receiving it is registered under that phone number ID.
type kapsoEvent struct {
	PhoneNumberID string            `json:"phone_number_id"`
	Message       *kapsoMessage     `json:"message"`
	Conversation  kapsoConversation `json:"conversation"`
}

type kapsoMessage struct {
	ProviderMessage
	Kapso struct {
		Direction string `json:"direction"`
		Origin    string `json:"origin"`
	} `json:"kapso"`
}

type kapsoConversation struct {
	ID          string `json:"id"`
	PhoneNumber string `json:"phone_number"`
}

// kapsoEntries turns a Kapso body into the entries Meta's payload would hold,
// one per message. Events that need no answer give none.
func kapsoEntries(body []byte) ([]ProviderEntry, error) {
	var payload struct {
		kapsoEvent
		Data []kapsoEvent `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("failed to parse payload: %w", err)
	}
	events := payload.Data
	if payload.Message != nil {
		events = []kapsoEvent{payload.kapsoEvent}
	}

	var entries []ProviderEntry
	for _, event := range events {
		msg := event.Message
		// Our own replies and the imported history are not requests.
		if msg == nil || (msg.Kapso.Direction != "" && msg.Kapso.Direction != "inbound") || msg.Kapso.Origin == "history_sync" {
			continue
		}
		phone := digits(msg.From)
		if phone == "" {
			phone = digits(event.Conversation.PhoneNumber)
		}
		// A user known only by a WhatsApp username has no number to answer.
		if phone == "" {
			continue
		}
		message := msg.ProviderMessage
		message.From = phone
		entries = append(entries, ProviderEntry{ID: event.PhoneNumberID, Changes: []ProviderChange{{Value: ProviderValue{
			Messages:      []ProviderMessage{message},
			Contacts:      []ProviderContact{{WaID: phone}},
			Conversations: []ProviderConversation{{ID: event.Conversation.ID}},
		}}}})
	}
	return entries, nil
}

// digits keeps the digits of a phone number, as Meta writes a wa_id.
func digits(phone string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, phone)
}
