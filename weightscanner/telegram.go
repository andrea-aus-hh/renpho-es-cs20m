package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"time"
)

// TelegramListener sends every final weight as a message from a Telegram bot.
type TelegramListener struct {
	apiBase string // https://api.telegram.org, replaced in tests
	token   string
	chatID  string
	client  *http.Client
}

func NewTelegramListener(token, chatID string) *TelegramListener {
	return &TelegramListener{
		apiBase: "https://api.telegram.org",
		token:   token,
		chatID:  chatID,
		client:  &http.Client{Timeout: 10 * time.Second},
	}
}

func (t *TelegramListener) Handle(event WeightEvent) error {
	text := fmt.Sprintf("⚖️ %.2f kg\n%s", event.Weight, formatForDisplay(event.At))
	resp, err := t.client.PostForm(t.apiBase+"/bot"+t.token+"/sendMessage", url.Values{
		"chat_id": {t.chatID},
		"text":    {text},
	})
	if err != nil {
		// A *url.Error repeats the request URL, which contains the token: keep only the cause.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return fmt.Errorf("sending Telegram message: %w", err)
	}
	defer resp.Body.Close()

	var reply struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		return fmt.Errorf("reading Telegram reply (HTTP %d): %w", resp.StatusCode, err)
	}
	if !reply.OK {
		return fmt.Errorf("Telegram refused the message (HTTP %d): %s", resp.StatusCode, reply.Description)
	}
	log.Printf("Sent %.2f Kg to Telegram", event.Weight)
	return nil
}
