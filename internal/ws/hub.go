package ws

import "sync"

// Client is one open socket. UserID is 0 for guests. A client counts as
// visible until its page reports otherwise.
type Client struct {
	Send   chan []byte
	UserID int64

	hidden bool // guarded by Hub.mu
}

type Hub struct {
	mu    sync.Mutex
	rooms map[int64]map[*Client]bool
}

func NewHub() *Hub {
	return &Hub{rooms: make(map[int64]map[*Client]bool)}
}

func (h *Hub) Register(roomID int64, c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rooms[roomID] == nil {
		h.rooms[roomID] = make(map[*Client]bool)
	}
	h.rooms[roomID][c] = true
}

func (h *Hub) Unregister(roomID int64, c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if clients, ok := h.rooms[roomID]; ok {
		delete(clients, c)
		if len(clients) == 0 {
			delete(h.rooms, roomID)
		}
	}
}

func (h *Hub) Broadcast(roomID int64, msg []byte) {
	h.BroadcastExcept(roomID, msg, nil)
}

// BroadcastExcept sends to every client of the room but one, so a typing
// event does not echo back to the person typing.
func (h *Hub) BroadcastExcept(roomID int64, msg []byte, except *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.rooms[roomID] {
		if c == except {
			continue
		}
		select {
		case c.Send <- msg:
		default:
			// slow client, drop message rather than block the broadcaster
		}
	}
}

// SetVisible records whether the page behind the socket is in the foreground.
func (h *Hub) SetVisible(c *Client, visible bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c.hidden = !visible
}

// UserWatching reports whether the signed-in user has a foreground page open
// on the room. Phones freeze background sockets without closing them, and a
// forgotten desktop tab stays connected forever, so "has a socket" is not
// enough to decide that a push notification is redundant.
func (h *Hub) UserWatching(roomID, userID int64) bool {
	if userID == 0 {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.rooms[roomID] {
		if c.UserID == userID && !c.hidden {
			return true
		}
	}
	return false
}
