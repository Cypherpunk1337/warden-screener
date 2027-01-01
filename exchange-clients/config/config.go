package config

import "net/url"

type MarketConfig struct {
	BaseURL   string
	WsBaseURL string
	WsProxy   *url.URL
}
