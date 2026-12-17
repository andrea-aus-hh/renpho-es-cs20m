package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testToken = "123456:SECRET-TOKEN"

func newTestTelegram(serverURL string) *TelegramListener {
	t := NewTelegramListener(testToken, "42")
	t.apiBase = serverURL
	return t
}

func TestTelegramSendsWeightToChat(t *testing.T) {
	var gotPath, gotChat, gotText string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotChat = r.FormValue("chat_id")
		gotText = r.FormValue("text")
		w.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
	}))
	defer server.Close()

	at := time.Date(2026, 12, 18, 6, 12, 0, 0, time.UTC)
	if err := newTestTelegram(server.URL).Handle(WeightEvent{Weight: 80.15, At: at}); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/bot"+testToken+"/sendMessage" {
		t.Errorf("path = %q", gotPath)
	}
	if gotChat != "42" {
		t.Errorf("chat_id = %q, want 42", gotChat)
	}
	if want := "⚖️ 80.15 kg\n18/12/2026 07:12:00 CET"; gotText != want {
		t.Errorf("text = %q, want %q", gotText, want)
	}
}

func TestTelegramReportsRefusal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`))
	}))
	defer server.Close()

	err := newTestTelegram(server.URL).Handle(WeightEvent{Weight: 80, At: time.Now()})
	if err == nil || !strings.Contains(err.Error(), "chat not found") {
		t.Errorf("got %v, want Telegram's description in the error", err)
	}
}

func TestTelegramErrorDoesNotLeakToken(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close() // nothing listens any more: the request fails with a network error

	err := newTestTelegram(server.URL).Handle(WeightEvent{Weight: 80, At: time.Now()})
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "SECRET-TOKEN") {
		t.Errorf("error leaks the token: %q", err.Error())
	}
}
