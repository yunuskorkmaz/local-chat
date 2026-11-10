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

func TestHub_BroadcastExceptSkipsSender(t *testing.T) {
	hub := NewHub()
	sender := &Client{Send: make(chan []byte, 1)}
	other := &Client{Send: make(chan []byte, 1)}
	hub.Register(1, sender)
	hub.Register(1, other)

	hub.BroadcastExcept(1, []byte("typing"), sender)

	select {
	case <-sender.Send:
		t.Error("sender must not receive its own frame")
	default:
	}
	select {
	case msg := <-other.Send:
		if string(msg) != "typing" {
			t.Errorf("unexpected message: %s", msg)
		}
	default:
		t.Error("other client should receive the frame")
	}
}

func TestHub_UserWatching(t *testing.T) {
	hub := NewHub()
	phone := &Client{Send: make(chan []byte, 1), UserID: 7}
	desktop := &Client{Send: make(chan []byte, 1), UserID: 7}
	hub.Register(1, phone)
	hub.Register(1, desktop)

	if !hub.UserWatching(1, 7) {
		t.Fatal("a newly connected client counts as watching")
	}
	hub.SetVisible(phone, false)
	if !hub.UserWatching(1, 7) {
		t.Error("the visible desktop tab is still watching")
	}
	hub.SetVisible(desktop, false)
	if hub.UserWatching(1, 7) {
		t.Error("no visible client left, user is not watching")
	}
	if hub.UserWatching(2, 7) || hub.UserWatching(1, 8) {
		t.Error("other rooms and other users are not watching")
	}
	hub.SetVisible(phone, true)
	if !hub.UserWatching(1, 7) {
		t.Error("a client that became visible again is watching")
	}
	hub.Unregister(1, phone)
	hub.Unregister(1, desktop)
	if hub.UserWatching(1, 7) {
		t.Error("no clients left")
	}
}

func TestHub_GuestsNeverCountAsWatching(t *testing.T) {
	hub := NewHub()
	hub.Register(1, &Client{Send: make(chan []byte, 1), UserID: 0})
	if hub.UserWatching(1, 0) {
		t.Error("user id 0 (guest) must never match")
	}
}
