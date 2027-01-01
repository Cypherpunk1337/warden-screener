package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strconv"
	"time"
)

const apiBaseURL = "https://api.telegram.org"

type Bot struct {
	baseURL       string
	token         string
	client        *http.Client
	sendRetries   int
	sendBaseDelay time.Duration
}

type Config struct {
	BaseURL       string
	Token         string
	SendRetries   int
	SendBaseDelay time.Duration
}

func NewBot(cfg Config) *Bot {
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = apiBaseURL
	}
	return &Bot{
		baseURL:       baseURL,
		token:         cfg.Token,
		client:        &http.Client{Timeout: 10 * time.Second},
		sendRetries:   cfg.SendRetries,
		sendBaseDelay: cfg.SendBaseDelay,
	}
}

type sendMessageRequest struct {
	ChatID    int64  `json:"chat_id"`
	Text      string `json:"text"`
	ParseMode string `json:"parse_mode,omitempty"`
}

type sendPhotoRequest struct {
	ChatID    int64  `json:"chat_id"`
	Photo     string `json:"photo"`
	Caption   string `json:"caption"`
	ParseMode string `json:"parse_mode"`
}

type photoMessage struct {
	Photo []struct {
		FileID string `json:"file_id"`
	} `json:"photo"`
}

type setWebhookRequest struct {
	URL         string `json:"url"`
	SecretToken string `json:"secret_token,omitempty"`
}

type apiResponse struct {
	OK          bool            `json:"ok"`
	Description string          `json:"description"`
	ErrorCode   int             `json:"error_code"`
	Result      json.RawMessage `json:"result"`
}

func (b *Bot) SendHTML(ctx context.Context, chatID int64, html string) error {
	body := sendMessageRequest{ChatID: chatID, Text: html, ParseMode: "HTML"}
	return b.callWithRetry(ctx, "sendMessage", body)
}

func (b *Bot) SendPlain(ctx context.Context, chatID int64, text string) error {
	body := sendMessageRequest{ChatID: chatID, Text: text}
	return b.callWithRetry(ctx, "sendMessage", body)
}

func (b *Bot) SendPhoto(ctx context.Context, chatID int64, png []byte, captionHTML string) (string, error) {
	var payload bytes.Buffer
	form := multipart.NewWriter(&payload)
	fields := [][2]string{{"chat_id", strconv.FormatInt(chatID, 10)}, {"caption", captionHTML}, {"parse_mode", "HTML"}}
	for _, field := range fields {
		if err := form.WriteField(field[0], field[1]); err != nil {
			return "", fmt.Errorf("write field: %w", err)
		}
	}
	part, err := form.CreateFormFile("photo", "chart.png")
	if err != nil {
		return "", fmt.Errorf("create form file: %w", err)
	}
	if _, err := part.Write(png); err != nil {
		return "", fmt.Errorf("write photo: %w", err)
	}
	if err := form.Close(); err != nil {
		return "", fmt.Errorf("close form: %w", err)
	}

	result, err := b.post(ctx, "sendPhoto", form.FormDataContentType(), payload.Bytes())
	if err != nil {
		return "", err
	}
	var message photoMessage
	if err := json.Unmarshal(result, &message); err != nil {
		return "", fmt.Errorf("parse photo result: %w", err)
	}
	if len(message.Photo) == 0 {
		return "", errors.New("telegram sendPhoto returned no photo sizes")
	}
	return message.Photo[len(message.Photo)-1].FileID, nil
}

func (b *Bot) SendPhotoByID(ctx context.Context, chatID int64, fileID, captionHTML string) error {
	return b.call(ctx, "sendPhoto", sendPhotoRequest{ChatID: chatID, Photo: fileID, Caption: captionHTML, ParseMode: "HTML"})
}

func (b *Bot) callWithRetry(ctx context.Context, method string, body any) error {
	delay := b.sendBaseDelay
	var lastErr error
	attempts := b.sendRetries + 1
	for i := 0; i < attempts; i++ {
		err := b.call(ctx, method, body)
		if err == nil {
			return nil
		}
		lastErr = err
		if !isRetryable(err) || i == attempts-1 {
			return err
		}
		slog.Warn("telegram call retry", "method", method, "attempt", i+1, "delay", delay, "error", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay *= 3
	}
	return lastErr
}

func (b *Bot) call(ctx context.Context, method string, body any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	_, err = b.post(ctx, method, "application/json", raw)
	return err
}

func (b *Bot) post(ctx context.Context, method, contentType string, payload []byte) (json.RawMessage, error) {
	if b.token == "" {
		return nil, errors.New("telegram bot token not configured")
	}
	url := fmt.Sprintf("%s/bot%s/%s", b.baseURL, b.token, method)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("new request: %w", err)
	}
	req.Header.Set("Content-Type", contentType)

	resp, err := b.client.Do(req)
	if err != nil {
		return nil, &apiError{Retryable: true, Wrapped: err}
	}
	defer resp.Body.Close()

	data, _ := io.ReadAll(resp.Body)
	var parsed apiResponse
	_ = json.Unmarshal(data, &parsed)

	if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
		return nil, &apiError{Retryable: true, StatusCode: resp.StatusCode, Description: parsed.Description}
	}
	if resp.StatusCode >= 400 {
		return nil, &apiError{StatusCode: resp.StatusCode, Description: parsed.Description}
	}
	if !parsed.OK {
		return nil, &apiError{StatusCode: resp.StatusCode, Description: parsed.Description}
	}
	return parsed.Result, nil
}

type apiError struct {
	Retryable   bool
	StatusCode  int
	Description string
	Wrapped     error
}

func (e *apiError) Error() string {
	if e.Wrapped != nil {
		return fmt.Sprintf("telegram api: %s", e.Wrapped.Error())
	}
	return fmt.Sprintf("telegram api: status=%d description=%q", e.StatusCode, e.Description)
}

func (e *apiError) Unwrap() error { return e.Wrapped }

func IsForbidden(err error) bool {
	var ae *apiError
	return errors.As(err, &ae) && ae.StatusCode == http.StatusForbidden
}

func isRetryable(err error) bool {
	var ae *apiError
	if errors.As(err, &ae) {
		return ae.Retryable
	}
	return false
}
