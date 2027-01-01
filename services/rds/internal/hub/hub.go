package hub

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	"warden/services/rds/internal/client"
	"warden/services/rds/internal/message"
)

type BroadcastMessage struct {
	Channel    string
	Exchange   string
	MarketType string
	Symbol     string
	BaseAsset  string
	EventType  string
	Timeframe  string
	Amount     float64
	Move       float64
	Distance   float64
	Density    *message.DensityRoute
	Payload    json.RawMessage
}

type DirectMessage struct {
	Payload []byte
}

type Hub struct {
	clients    map[*client.Client]struct{}
	register   chan *client.Client
	unregister chan *client.Client
	broadcast  chan BroadcastMessage
	direct     chan DirectMessage

	connections prometheus.Gauge
}

func New(reg prometheus.Registerer) *Hub {
	connections := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "rds_connections",
		Help: "Active WebSocket connections",
	})
	reg.MustRegister(connections)

	return &Hub{
		clients:     make(map[*client.Client]struct{}),
		register:    make(chan *client.Client, 256),
		unregister:  make(chan *client.Client, 256),
		broadcast:   make(chan BroadcastMessage, 256),
		direct:      make(chan DirectMessage, 256),
		connections: connections,
	}
}

func (h *Hub) Register(c *client.Client) {
	h.register <- c
}

func (h *Hub) Unregister(c *client.Client) {
	h.unregister <- c
}

func (h *Hub) Broadcast(msg BroadcastMessage) {
	h.broadcast <- msg
}

func (h *Hub) SendDirect(msg DirectMessage) {
	h.direct <- msg
}

func (h *Hub) removeClient(c *client.Client) bool {
	if _, ok := h.clients[c]; !ok {
		return false
	}
	c.CloseSend()
	delete(h.clients, c)
	return true
}

func (h *Hub) updateMetrics() {
	h.connections.Set(float64(len(h.clients)))
}

func (h *Hub) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			for c := range h.clients {
				c.CloseSend()
				delete(h.clients, c)
			}
			return

		case c := <-h.register:
			h.clients[c] = struct{}{}
			slog.Info("client connected", "total", len(h.clients))
			h.updateMetrics()

		case c := <-h.unregister:
			if h.removeClient(c) {
				slog.Info("client disconnected", "total", len(h.clients))
				h.updateMetrics()
			}

		case msg := <-h.broadcast:
			for c := range h.clients {
				ids, entered := c.MatchingSubscriptionIDs(msg.Channel, msg.Exchange, msg.MarketType, msg.Symbol, msg.BaseAsset, msg.EventType, msg.Timeframe, msg.Amount, msg.Move, msg.Distance, msg.Density)
				if len(ids) == 0 {
					continue
				}
				out := message.Outbound{
					Type:           msg.Channel,
					SubscriptionID: ids[0],
					Payload:        msg.Payload,
				}
				if len(ids) > 1 {
					out.SubscriptionIDs = ids
				}
				out.EnteredIDs = entered
				data, err := json.Marshal(out)
				if err != nil {
					slog.Error("marshal outbound failed", "error", err)
					continue
				}
				select {
				case c.Send <- data:
				default:
					h.removeClient(c)
					slog.Warn("client send buffer full, disconnected")
					h.updateMetrics()
				}
			}

		case msg := <-h.direct:
			for c := range h.clients {
				select {
				case c.Send <- msg.Payload:
				default:
					h.removeClient(c)
					slog.Warn("client send buffer full, disconnected")
					h.updateMetrics()
				}
			}
		}
	}
}
