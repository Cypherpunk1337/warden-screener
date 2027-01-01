package main

import (
	"log/slog"
	"net/http"

	"github.com/gorilla/websocket"
	"warden/services/rds/internal/client"
	"warden/services/rds/internal/hub"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func wsHandler(h *hub.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			slog.Error("ws upgrade failed", "error", err)
			return
		}
		c := client.New(conn, h.Register, h.Unregister)
		go c.Run()
	}
}
