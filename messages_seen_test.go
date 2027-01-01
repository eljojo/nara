package nara

import (
	"encoding/json"
	"sync"
	"testing"

	"github.com/eljojo/nara/types"
)

type fakeMQTTMessage struct {
	topic   string
	payload []byte
}

func (m fakeMQTTMessage) Duplicate() bool   { return false }
func (m fakeMQTTMessage) Qos() byte         { return 0 }
func (m fakeMQTTMessage) Retained() bool    { return false }
func (m fakeMQTTMessage) Topic() string     { return m.topic }
func (m fakeMQTTMessage) MessageID() uint16 { return 0 }
func (m fakeMQTTMessage) Payload() []byte   { return m.payload }
func (m fakeMQTTMessage) Ack()              {}

func TestMessagesSeenMonotonicAndSetValuesFrom(t *testing.T) {
	ln := testNara(t, "observer")

	if ln.Me.Status.MessagesSeen != 0 {
		t.Fatalf("expected initial MessagesSeen=0, got %d", ln.Me.Status.MessagesSeen)
	}

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ln.Network.recordMessageSeen()
		}()
	}
	wg.Wait()

	ln.Me.mu.Lock()
	got := ln.Me.Status.MessagesSeen
	ln.Me.mu.Unlock()
	if got != 20 {
		t.Fatalf("expected MessagesSeen=20 after concurrent increments, got %d", got)
	}

	// setValuesFrom copies higher values and never moves backwards on stale updates.
	peer := NewNara(types.NaraName("peer"))
	peer.Status.setValuesFrom(NaraStatus{MessagesSeen: 42})
	if peer.Status.MessagesSeen != 42 {
		t.Fatalf("expected peer MessagesSeen=42, got %d", peer.Status.MessagesSeen)
	}
	peer.Status.setValuesFrom(NaraStatus{MessagesSeen: 7})
	if peer.Status.MessagesSeen != 42 {
		t.Fatalf("expected peer MessagesSeen to stay 42 on stale update, got %d", peer.Status.MessagesSeen)
	}

	// JSON serialization includes messages_seen when non-zero and omits when zero.
	encoded, err := json.Marshal(peer.Status)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	var decoded NaraStatus
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if decoded.MessagesSeen != 42 {
		t.Fatalf("expected decoded MessagesSeen=42, got %d", decoded.MessagesSeen)
	}
}

func TestMessagesSeenMQTTHandlers(t *testing.T) {
	ln := testNara(t, "listener")

	// Drain inboxes so handlers never block.
	ln.Network.heyThereInbox = make(chan SyncEvent, 4)
	ln.Network.newspaperInbox = make(chan NewspaperEvent, 4)

	// Invalid JSON must not increment.
	ln.Network.heyThereHandler(nil, fakeMQTTMessage{
		topic:   "nara/plaza/hey_there",
		payload: []byte("{not-json"),
	})
	// Own message must not increment.
	ownPayload, _ := json.Marshal(SyncEvent{
		Service:  ServiceHeyThere,
		HeyThere: &HeyThereEvent{From: ln.Me.Name},
	})
	ln.Network.heyThereHandler(nil, fakeMQTTMessage{
		topic:   "nara/plaza/hey_there",
		payload: ownPayload,
	})
	if ln.Me.Status.MessagesSeen != 0 {
		t.Fatalf("expected MessagesSeen=0 for invalid/self messages, got %d", ln.Me.Status.MessagesSeen)
	}

	// Valid peer hey-there increments.
	peerPayload, _ := json.Marshal(SyncEvent{
		Service:  ServiceHeyThere,
		HeyThere: &HeyThereEvent{From: types.NaraName("alice")},
	})
	ln.Network.heyThereHandler(nil, fakeMQTTMessage{
		topic:   "nara/plaza/hey_there",
		payload: peerPayload,
	})

	// Valid peer newspaper increments.
	statusJSON, _ := json.Marshal(NaraStatus{MessagesSeen: 99})
	newsPayload, _ := json.Marshal(map[string]json.RawMessage{
		"Status": statusJSON,
	})
	ln.Network.newspaperHandler(nil, fakeMQTTMessage{
		topic:   "nara/newspaper/alice",
		payload: newsPayload,
	})

	ln.Me.mu.Lock()
	got := ln.Me.Status.MessagesSeen
	ln.Me.mu.Unlock()
	if got != 2 {
		t.Fatalf("expected MessagesSeen=2 after valid peer messages, got %d", got)
	}
}
