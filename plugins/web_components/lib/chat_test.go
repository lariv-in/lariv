package lib

import (
	"context"
	"iter"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type stubChat struct {
	stream chan ChatMessage

	mu      sync.Mutex
	sent    []ChatInput
	stopped bool
}

func (s *stubChat) Stream(ctx context.Context) iter.Seq2[ChatMessage, error] {
	return func(yield func(ChatMessage, error) bool) {
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-s.stream:
				if !ok {
					return
				}
				if !yield(msg, nil) {
					return
				}
			}
		}
	}
}

func (s *stubChat) Send(_ context.Context, input ChatInput) error {
	s.mu.Lock()
	s.sent = append(s.sent, input)
	s.mu.Unlock()
	return nil
}

func (s *stubChat) Stop(_ context.Context) error {
	s.mu.Lock()
	s.stopped = true
	s.mu.Unlock()
	return nil
}

func TestChatWSHandler(t *testing.T) {
	chat := &stubChat{
		stream: make(chan ChatMessage, 4),
	}

	srv := httptest.NewServer(ChatWSHandler(chat))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	// 1. Streamed partial and final messages.
	chat.stream <- ChatMessage{Type: "text", Partial: true, HTML: "<p>part</p>"}
	chat.stream <- ChatMessage{Type: "turn_done"}

	var m1, m2 ChatMessage
	if err := conn.ReadJSON(&m1); err != nil {
		t.Fatalf("read m1: %v", err)
	}
	if m1.Type != "text" || !m1.Partial || m1.HTML != "<p>part</p>" {
		t.Fatalf("unexpected m1: %+v", m1)
	}
	if err := conn.ReadJSON(&m2); err != nil {
		t.Fatalf("read m2: %v", err)
	}
	if m2.Type != "turn_done" {
		t.Fatalf("unexpected m2: %+v", m2)
	}

	// 3. Incoming Send and Stop.
	if err := conn.WriteJSON(ChatInput{Message: " ping ", Files: []any{7}}); err != nil {
		t.Fatalf("write send: %v", err)
	}
	if err := conn.WriteJSON(ChatInput{Stop: true}); err != nil {
		t.Fatalf("write stop: %v", err)
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		chat.mu.Lock()
		done := len(chat.sent) == 1 && chat.stopped
		chat.mu.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	chat.mu.Lock()
	defer chat.mu.Unlock()
	if len(chat.sent) != 1 || chat.sent[0].Message != "ping" || len(chat.sent[0].Files) != 1 {
		t.Fatalf("unexpected sent inputs: %+v", chat.sent)
	}
	if !chat.stopped {
		t.Fatal("expected Stop to be called")
	}
}
