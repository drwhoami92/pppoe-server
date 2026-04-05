package api

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"isp-billing/internal/domain"
	"isp-billing/internal/service"
)

// ─── WebSocket Hub ────────────────────────────────────────────────────────────

type Hub struct {
	mu      sync.RWMutex
	clients map[*wsClient]struct{}
	billing *service.BillingService
}

type wsClient struct {
	conn *websocket.Conn
	send chan []byte
}

var globalHub *Hub

func NewHub(billing *service.BillingService) *Hub {
	return &Hub{
		clients: make(map[*wsClient]struct{}),
		billing: billing,
	}
}

func (h *Hub) register(c *wsClient) {
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	log.Printf("[ws] client connected (total: %d)", len(h.clients))
}

func (h *Hub) unregister(c *wsClient) {
	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
	log.Printf("[ws] client disconnected (total: %d)", len(h.clients))
}

// Broadcast sends a message to all connected clients.
func (h *Hub) Broadcast(msg []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		select {
		case c.send <- msg:
		default:
			// slow client — drop
		}
	}
}

// StartHub launches the Redis subscriber and periodic stats broadcaster.
func StartHub(hub *Hub) {
	globalHub = hub

	// Subscribe to Redis session events
	go hub.billing.GetRedisEvents(func(evt *domain.SessionEvent) {
		data, _ := json.Marshal(evt)
		hub.Broadcast(data)
	})

	// Periodic system stats push every 5s
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		for range ticker.C {
			stats := hub.billing.GetSystemStats()
			msg := map[string]interface{}{
				"type":      "stats",
				"timestamp": time.Now(),
				"data":      stats,
			}
			data, _ := json.Marshal(msg)
			hub.Broadcast(data)
		}
	}()
}

// ─── Upgrader ─────────────────────────────────────────────────────────────────

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		return true // restrict in production
	},
}

// WebSocketStreamHandler upgrades the connection and registers the client with the Hub.
func WebSocketStreamHandler(billing *service.BillingService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("[ws] upgrade error: %v", err)
			return
		}

		client := &wsClient{
			conn: conn,
			send: make(chan []byte, 256),
		}

		if globalHub != nil {
			globalHub.register(client)
			defer globalHub.unregister(client)
		}
		defer conn.Close()

		// Push initial state immediately
		stats := billing.GetSystemStats()
		initial, _ := json.Marshal(map[string]interface{}{
			"type":      "stats",
			"timestamp": time.Now(),
			"data":      stats,
		})
		conn.WriteMessage(websocket.TextMessage, initial)

		// Write pump
		go func() {
			for msg := range client.send {
				if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
					return
				}
			}
		}()

		// Read pump (keep-alive + ping handling)
		conn.SetReadLimit(512)
		conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		conn.SetPongHandler(func(string) error {
			conn.SetReadDeadline(time.Now().Add(60 * time.Second))
			return nil
		})

		pingTicker := time.NewTicker(30 * time.Second)
		defer pingTicker.Stop()

		for {
			select {
			case <-pingTicker.C:
				if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
					return
				}
			default:
				_, _, err := conn.ReadMessage()
				if err != nil {
					return
				}
			}
		}
	}
}
