package api

import (
	"net/http"
	"strings"
)

const (
	clientIDHeader    = "X-Client-Id"
	maxClientIDLength = 64
)

func clientID(r *http.Request) string {
	id := strings.TrimSpace(r.Header.Get(clientIDHeader))
	if len(id) > maxClientIDLength {
		return ""
	}
	return id
}
