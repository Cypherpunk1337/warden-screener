package telegram

import "errors"

var ErrNotConfigured = errors.New("telegram is not configured")

type Recipient struct {
	chatID int64
}

func NewRecipient(token string, chatID int64) *Recipient {
	if token == "" {
		chatID = 0
	}
	return &Recipient{chatID: chatID}
}

func (r *Recipient) Configured() bool {
	return r.chatID != 0
}

func (r *Recipient) ChatID() (int64, error) {
	if r.chatID == 0 {
		return 0, ErrNotConfigured
	}
	return r.chatID, nil
}
