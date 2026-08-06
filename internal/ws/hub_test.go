package ws

import (
	"testing"
	"time"
)

func TestHub_BroadcastToRegisteredClients(t *testing.T) {
	hub := NewHub()
	c1 := &Client{Send: make(chan []byte, 1)}
	c2 := &Client{Send: make(chan []byte, 1)}
	hub.Register(1, c1)
	hub.Register(1, c2)

	hub.Broadcast(1, []byte("hello"))

	for _, c := range []*Client{c1, c2} {
		select {
		case msg := <-c.Send:
			if string(msg) != "hello" {
				t.Errorf("unexpected message: %s", msg)
			}
		default:
			t.Error("expected client to receive broadcast message")
		}
	}
}

func TestHub_BroadcastDoesNotCrossRooms(t *testing.T) {
	hub := NewHub()
	c1 := &Client{Send: make(chan []byte, 1)}
	hub.Register(1, c1)

	hub.Broadcast(2, []byte("other room"))

	select {
	case <-c1.Send:
		t.Error("client should not receive message from a different room")
	default:
	}
}

func TestHub_Unregister(t *testing.T) {
	hub := NewHub()
	c1 := &Client{Send: make(chan []byte, 1)}
	hub.Register(1, c1)
	hub.Unregister(1, c1)

	hub.Broadcast(1, []byte("hello"))

	select {
	case <-c1.Send:
		t.Error("unregistered client should not receive broadcast")
	default:
	}
}

func TestHub_SlowClientDoesNotBlock(t *testing.T) {
	hub := NewHub()
	c1 := &Client{Send: make(chan []byte)} // unbuffered, nobody reads it
	hub.Register(1, c1)

	done := make(chan struct{})
	go func() {
		hub.Broadcast(1, []byte("hello"))
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("broadcast blocked on slow client")
	}
}
