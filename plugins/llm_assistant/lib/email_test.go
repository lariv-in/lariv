package lib

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/mail"
	"strconv"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func setupMockFS(app *core.App, nodes map[int64]fsLib.NodeInfo, contents map[int64][]byte) {
	byPath := map[string]fsLib.NodeInfo{}
	for _, n := range nodes {
		byPath[n.SlashPath] = n
	}
	app.SetItem(fsLib.GetNodeFunc(func(_ context.Context, id int64) (fsLib.NodeInfo, bool, error) {
		n, ok := nodes[id]
		return n, ok, nil
	}), "filesystem", "services", "get_node")
	app.SetItem(fsLib.GetNodeByPathFunc(func(_ context.Context, slashPath string) (fsLib.NodeInfo, bool, error) {
		n, ok := byPath[slashPath]
		return n, ok, nil
	}), "filesystem", "services", "get_by_path")
	app.SetItem(fsLib.OpenNodeFunc(func(_ context.Context, id int64) (io.ReadCloser, fsLib.NodeInfo, int64, error) {
		n, ok := nodes[id]
		if !ok {
			return nil, fsLib.NodeInfo{}, 0, io.EOF
		}
		data := contents[id]
		return io.NopCloser(bytes.NewReader(data)), n, int64(len(data)), nil
	}), "filesystem", "services", "open_node")
}

func TestParseSendEmailArgs(t *testing.T) {
	app := &core.App{}
	setupMockFS(app, map[int64]fsLib.NodeInfo{
		10: {ID: 10, Name: "report.pdf", SlashPath: "/docs/report.pdf"},
		11: {ID: 11, Name: "notes.txt", SlashPath: "/docs/notes.txt"},
		12: {ID: 12, Name: "folder", SlashPath: "/docs", IsDirectory: true},
		13: {ID: 13, Name: "huge.bin", SlashPath: "/docs/huge.bin"},
	}, map[int64][]byte{
		10: []byte("%PDF-1.4 hello"),
		11: []byte("hello world"),
		13: bytes.Repeat([]byte("x"), MaxUploadBytes+1),
	})

	msg, err := parseSendEmailArgs(context.Background(), app, []any{map[string]any{
		"to":          []any{"Alice <alice@example.com>", "bob@example.com"},
		"cc":          "cc@example.com",
		"bcc":         []any{"audit@example.com"},
		"reply_to":    "reply@example.com",
		"subject":     "Quarterly Report",
		"body":        "Plain text body",
		"html":        "<p>HTML body</p>",
		"attachments": []any{int64(10), "/docs/notes.txt"},
	}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(msg.To) != 2 || len(msg.Cc) != 1 || len(msg.Bcc) != 1 || msg.ReplyTo == nil {
		t.Fatalf("unexpected addresses: %+v", msg)
	}
	if len(msg.Attachments) != 2 || msg.Attachments[0].VNodeID != 10 || msg.Attachments[1].VNodeID != 11 {
		t.Fatalf("unexpected attachments: %+v", msg.Attachments)
	}

	cases := []struct {
		name string
		args []any
	}{
		{"missing arg", nil},
		{"non-object", []any{"oops"}},
		{"missing to", []any{map[string]any{"subject": "S", "body": "B"}}},
		{"invalid to", []any{map[string]any{"to": "not-an-email", "subject": "S", "body": "B"}}},
		{"empty subject", []any{map[string]any{"to": "a@example.com", "subject": "   ", "body": "B"}}},
		{"crlf subject", []any{map[string]any{"to": "a@example.com", "subject": "Hi\r\nBcc: x@y.com", "body": "B"}}},
		{"crlf to", []any{map[string]any{"to": "a@example.com\nX-Bad: 1", "subject": "S", "body": "B"}}},
		{"missing body and html", []any{map[string]any{"to": "a@example.com", "subject": "S"}}},
		{"directory attachment", []any{map[string]any{"to": "a@example.com", "subject": "S", "body": "B", "attachments": []any{int64(12)}}}},
		{"oversized attachment", []any{map[string]any{"to": "a@example.com", "subject": "S", "body": "B", "attachments": []any{int64(13)}}}},
	}
	for _, tc := range cases {
		if _, err := parseSendEmailArgs(context.Background(), app, tc.args); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}
}

func TestBuildMIMEMessage(t *testing.T) {
	from := &mail.Address{Name: "Lariv", Address: "bot@example.com"}
	to := []*mail.Address{{Address: "alice@example.com"}}
	cc := []*mail.Address{{Address: "cc@example.com"}}
	bcc := []*mail.Address{{Address: "secret@example.com"}}
	replyTo := &mail.Address{Address: "reply@example.com"}

	// Plain + HTML + attachment -> multipart/mixed wrapping multipart/alternative + base64 attachment.
	raw, err := buildMIMEMessage(from, emailMessage{
		To:      to,
		Cc:      cc,
		Bcc:     bcc,
		ReplyTo: replyTo,
		Subject: "Report — Q4",
		Body:    "Hello plain",
		HTML:    "<p>Hello HTML</p>",
		Attachments: []emailAttachment{
			{
				VNodeID:  10,
				Name:     `quarterly "final".txt`,
				MimeType: "text/plain",
				Size:     11,
				Data:     []byte("hello world"),
			},
		},
	})
	if err != nil {
		t.Fatalf("buildMIMEMessage: %v", err)
	}
	s := string(raw)
	if strings.Contains(s, "Bcc:") || strings.Contains(s, "secret@example.com") {
		t.Fatalf("BCC must not appear in MIME message:\n%s", s)
	}
	for _, want := range []string{
		"From: \"Lariv\" <bot@example.com>\r\n",
		"To: <alice@example.com>\r\n",
		"Cc: <cc@example.com>\r\n",
		"Reply-To: <reply@example.com>\r\n",
		"Subject: =?utf-8?q?",
		"multipart/mixed",
		"multipart/alternative",
		"text/plain; charset=utf-8",
		"text/html; charset=utf-8",
		"Hello plain",
		"<p>Hello HTML</p>",
		base64.StdEncoding.EncodeToString([]byte("hello world")),
		"Content-Transfer-Encoding: base64",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in MIME message:\n%s", want, s)
		}
	}

	// Plain-only message.
	plainRaw, err := buildMIMEMessage(from, emailMessage{To: to, Subject: "Simple", Body: "Just text"})
	if err != nil {
		t.Fatalf("buildMIMEMessage plain: %v", err)
	}
	if !strings.Contains(string(plainRaw), "Content-Type: text/plain; charset=utf-8\r\n") {
		t.Fatalf("expected text/plain header, got:\n%s", plainRaw)
	}

	// HTML-only message.
	htmlRaw, err := buildMIMEMessage(from, emailMessage{To: to, Subject: "HTML", HTML: "<b>Hi</b>"})
	if err != nil {
		t.Fatalf("buildMIMEMessage html: %v", err)
	}
	if !strings.Contains(string(htmlRaw), "Content-Type: text/html; charset=utf-8\r\n") {
		t.Fatalf("expected text/html header, got:\n%s", htmlRaw)
	}
}

func TestSendSMTPMessageMockServer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	var (
		gotMailFrom string
		gotRcpts    []string
		gotData     string
	)
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		rw := bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))
		write := func(line string) {
			_, _ = rw.WriteString(line + "\r\n")
			_ = rw.Flush()
		}
		write("220 mock.local ESMTP ready")
		for {
			line, err := rw.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			upper := strings.ToUpper(line)
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				write("250-mock.local")
				write("250 OK")
			case strings.HasPrefix(upper, "MAIL FROM:"):
				gotMailFrom = strings.TrimSpace(line[len("MAIL FROM:"):])
				write("250 OK")
			case strings.HasPrefix(upper, "RCPT TO:"):
				gotRcpts = append(gotRcpts, strings.TrimSpace(line[len("RCPT TO:"):]))
				write("250 OK")
			case upper == "DATA":
				write("354 End data with <CR><LF>.<CR><LF>")
				var b strings.Builder
				for {
					dl, err := rw.ReadString('\n')
					if err != nil {
						return
					}
					if strings.TrimRight(dl, "\r\n") == "." {
						break
					}
					b.WriteString(dl)
				}
				gotData = b.String()
				write("250 OK")
			case upper == "QUIT":
				write("221 Bye")
				return
			default:
				write("250 OK")
			}
		}
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	prefs := Preferences{
		SMTPHost: host,
		SMTPPort: strconv.Itoa(port),
		SMTPFrom: "bot@example.com",
	}
	from, err := validateSMTPPrefs(prefs)
	if err != nil {
		t.Fatal(err)
	}
	msg := emailMessage{
		To:      []*mail.Address{{Address: "alice@example.com"}},
		Cc:      []*mail.Address{{Address: "bob@example.com"}},
		Bcc:     []*mail.Address{{Address: "secret@example.com"}, {Address: "ALICE@example.com"}},
		Subject: "Test SMTP",
		Body:    "Hello from mock SMTP",
	}
	raw, err := buildMIMEMessage(from, msg)
	if err != nil {
		t.Fatal(err)
	}
	if err := sendSMTPMessage(prefs, from, msg, raw); err != nil {
		t.Fatalf("sendSMTPMessage: %v", err)
	}
	<-done

	if gotMailFrom != "<bot@example.com>" {
		t.Fatalf("MAIL FROM = %q, want <bot@example.com>", gotMailFrom)
	}
	wantRcpts := []string{"<alice@example.com>", "<bob@example.com>", "<secret@example.com>"}
	if strings.Join(gotRcpts, ",") != strings.Join(wantRcpts, ",") {
		t.Fatalf("RCPT TO = %v, want %v", gotRcpts, wantRcpts)
	}
	if strings.Contains(gotData, "Bcc:") || strings.Contains(gotData, "secret@example.com") {
		t.Fatalf("Bcc leaked in DATA:\n%s", gotData)
	}
	if !strings.Contains(gotData, "Hello from mock SMTP") {
		t.Fatalf("body missing in DATA:\n%s", gotData)
	}
}

func TestSendEmailHITLBinding(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatal(err)
	}
	setupMockFS(app, map[int64]fsLib.NodeInfo{
		5: {ID: 5, Name: "summary.txt", SlashPath: "/docs/summary.txt"},
	}, map[int64][]byte{
		5: []byte("summary bytes"),
	})

	hub := NewTurnHub()
	app.SetItem(hub, busNamespace, busTurnHub)
	installHITLHooks(app, hub)
	installBuiltinTools(app)
	installScriptBindings(app)

	listDef, _ := GetTool(app, "list_script_env")
	listRes, err := listDef.Execute(context.Background(), app, ToolContext{}, nil)
	if err != nil {
		t.Fatalf("list_script_env: %v", err)
	}
	found := false
	for _, n := range listRes.(map[string]any)["names"].([]string) {
		if n == "lariv.send_email" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected lariv.send_email in list_script_env: %v", listRes)
	}

	getDef, _ := GetTool(app, "get_script_env")
	getRes, err := getDef.Execute(context.Background(), app, ToolContext{}, json.RawMessage(`{"name":"send_email"}`))
	if err != nil {
		t.Fatalf("get_script_env: %v", err)
	}
	if doc := getRes.(map[string]any)["doc"].(string); strings.Count(strings.ToLower(doc), "requires human approval") != 1 {
		t.Fatalf("unexpected doc: %q", doc)
	}

	const sessionID = int64(123)
	ch, unsub := hub.Subscribe(sessionID)
	defer unsub()

	runDef, _ := GetTool(app, "run_script")
	done := make(chan error, 1)
	go func() {
		_, err := runDef.Execute(context.Background(), app, ToolContext{
			SessionID: sessionID,
			UserID:    7,
			Role:      "admin",
		}, json.RawMessage(`{"source":"return lariv.send_email({ to = 'alice@example.com', cc = {'bob@example.com'}, bcc = 'audit@example.com', reply_to = 'support@example.com', subject = 'Hello <World>', body = 'Plain text', html = '<script>alert(1)</script><p>Hi</p>', attachments = { 5 } })"}`))
		done <- err
	}()

	msg := <-ch
	if msg.Type != "hitl_request" {
		t.Fatalf("expected hitl_request, got %s", msg.Type)
	}
	payload := msg.Payload.(map[string]any)
	if payload["binding_name"] != "send_email" {
		t.Fatalf("unexpected binding_name: %v", payload["binding_name"])
	}
	preview := payload["html"].(string)
	for _, want := range []string{
		"alice@example.com",
		"bob@example.com",
		"audit@example.com",
		"support@example.com",
		"Hello &lt;World&gt;",
		"Plain text",
		"&lt;script&gt;alert(1)&lt;/script&gt;&lt;p&gt;Hi&lt;/p&gt;",
		"/docs/summary.txt",
		`href="/dashboard/filesystem/5"`,
		"13 B",
	} {
		if !strings.Contains(preview, want) {
			t.Errorf("preview missing %q:\n%s", want, preview)
		}
	}
	if strings.Contains(preview, "<script>") {
		t.Fatalf("preview must escape raw script tags:\n%s", preview)
	}

	// Deny the request and verify the error is returned.
	chat := NewSessionChat(app, nil, hub, usersLib.Actor{UserID: 7, Role: "admin"}, sessionID)
	if err := chat.Send(context.Background(), webcomponents.ChatInput{
		HITLID:   payload["id"].(string),
		HITLDeny: true,
	}); err != nil {
		t.Fatalf("Send deny: %v", err)
	}
	err = <-done
	if err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("expected denied error, got %v", err)
	}
}
