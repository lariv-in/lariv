package lib

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/a-h/templ"
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/llm_assistant/lib/fragments"
)

const smtpTimeout = 15 * time.Second

type emailAttachment struct {
	VNodeID   int64
	Name      string
	SlashPath string
	MimeType  string
	Size      int64
	Data      []byte
}

type emailMessage struct {
	To          []*mail.Address
	Cc          []*mail.Address
	Bcc         []*mail.Address
	ReplyTo     *mail.Address
	Subject     string
	Body        string
	HTML        string
	Attachments []emailAttachment
}

func execSendEmail(ctx context.Context, app *core.App, args []any) (any, error) {
	msg, err := parseSendEmailArgs(ctx, app, args)
	if err != nil {
		return nil, err
	}
	pool, err := dbPool(app)
	if err != nil {
		return nil, err
	}
	prefs, err := LoadPreferences(ctx, pool)
	if err != nil {
		return nil, err
	}
	from, err := validateSMTPPrefs(prefs)
	if err != nil {
		return nil, err
	}
	raw, err := buildMIMEMessage(from, msg)
	if err != nil {
		return nil, err
	}
	if err := sendSMTPMessage(prefs, from, msg, raw); err != nil {
		return nil, err
	}

	attMeta := make([]map[string]any, 0, len(msg.Attachments))
	for _, a := range msg.Attachments {
		attMeta = append(attMeta, map[string]any{
			"id":        a.VNodeID,
			"name":      a.Name,
			"path":      a.SlashPath,
			"mime_type": a.MimeType,
			"bytes":     a.Size,
		})
	}
	return map[string]any{
		"sent":        true,
		"from":        from.String(),
		"to":          formatAddrStrings(msg.To),
		"cc":          formatAddrStrings(msg.Cc),
		"bcc":         formatAddrStrings(msg.Bcc),
		"subject":     msg.Subject,
		"attachments": attMeta,
	}, nil
}

func formatSendEmailHITL(ctx context.Context, app *core.App, args []any) (templ.Component, error) {
	msg, err := parseSendEmailArgs(ctx, app, args)
	if err != nil {
		return nil, err
	}
	view := fragments.HITLSendEmailView{
		To:      formatAddrStrings(msg.To),
		Cc:      formatAddrStrings(msg.Cc),
		Bcc:     formatAddrStrings(msg.Bcc),
		Subject: msg.Subject,
		Body:    msg.Body,
		HTML:    msg.HTML,
	}
	if msg.ReplyTo != nil {
		view.ReplyTo = msg.ReplyTo.String()
	}
	if pool, err := dbPool(app); err == nil && pool != nil {
		if prefs, err := LoadPreferences(ctx, pool); err == nil {
			view.From = strings.TrimSpace(prefs.SMTPFrom)
			if _, cfgErr := validateSMTPPrefs(prefs); cfgErr != nil {
				view.Warning = cfgErr.Error()
			}
		}
	}
	view.Attachments = make([]fragments.HITLSendEmailAttachment, 0, len(msg.Attachments))
	for _, a := range msg.Attachments {
		view.Attachments = append(view.Attachments, fragments.HITLSendEmailAttachment{
			ID:       a.VNodeID,
			Name:     a.Name,
			Path:     a.SlashPath,
			MimeType: a.MimeType,
			SizeText: formatByteSize(a.Size),
			Href:     vnodeDetailHref(a.VNodeID),
		})
	}
	return fragments.HITLSendEmailPreview(view), nil
}

func validateSMTPPrefs(prefs Preferences) (*mail.Address, error) {
	host := strings.TrimSpace(prefs.SMTPHost)
	rawFrom := strings.TrimSpace(prefs.SMTPFrom)
	if host == "" || rawFrom == "" {
		return nil, errors.New("SMTP is not configured in Assistant Preferences")
	}
	if rawPort := strings.TrimSpace(prefs.SMTPPort); rawPort != "" {
		p, err := strconv.Atoi(rawPort)
		if err != nil || p < 1 || p > 65535 {
			return nil, fmt.Errorf("invalid SMTP port %q", rawPort)
		}
	}
	from, err := mail.ParseAddress(rawFrom)
	if err != nil || containsCRLF(from.String()) || containsCRLF(from.Address) {
		return nil, fmt.Errorf("invalid SMTP from address %q", rawFrom)
	}
	return from, nil
}

func parseSendEmailArgs(ctx context.Context, app *core.App, args []any) (emailMessage, error) {
	if len(args) < 1 || args[0] == nil {
		return emailMessage{}, errors.New("send_email requires an object argument")
	}
	obj, ok := args[0].(map[string]any)
	if !ok {
		return emailMessage{}, errors.New("send_email requires an object argument")
	}

	to, err := parseEmailAddressList("to", obj["to"])
	if err != nil {
		return emailMessage{}, err
	}
	if len(to) == 0 {
		return emailMessage{}, errors.New("send_email requires at least one 'to' address")
	}
	cc, err := parseEmailAddressList("cc", obj["cc"])
	if err != nil {
		return emailMessage{}, err
	}
	bcc, err := parseEmailAddressList("bcc", obj["bcc"])
	if err != nil {
		return emailMessage{}, err
	}
	replyTo, err := parseOptionalEmailAddress("reply_to", obj["reply_to"])
	if err != nil {
		return emailMessage{}, err
	}

	rawSubject, ok := obj["subject"].(string)
	if !ok {
		return emailMessage{}, errors.New("send_email requires 'subject' as a string")
	}
	subject := strings.TrimSpace(rawSubject)
	if subject == "" {
		return emailMessage{}, errors.New("send_email requires a non-empty 'subject'")
	}
	if containsCRLF(subject) {
		return emailMessage{}, errors.New("subject must not contain CR or LF characters")
	}

	body, err := parseOptionalString("body", obj["body"])
	if err != nil {
		return emailMessage{}, err
	}
	htmlBody, err := parseOptionalString("html", obj["html"])
	if err != nil {
		return emailMessage{}, err
	}
	if strings.TrimSpace(body) == "" && strings.TrimSpace(htmlBody) == "" {
		return emailMessage{}, errors.New("send_email requires at least one of 'body' or 'html'")
	}

	var attachments []emailAttachment
	if rawAtt, exists := obj["attachments"]; exists && rawAtt != nil {
		attachments, err = resolveEmailAttachments(ctx, app, rawAtt)
		if err != nil {
			return emailMessage{}, err
		}
	}

	return emailMessage{
		To:          to,
		Cc:          cc,
		Bcc:         bcc,
		ReplyTo:     replyTo,
		Subject:     subject,
		Body:        body,
		HTML:        htmlBody,
		Attachments: attachments,
	}, nil
}

func parseOptionalString(field string, raw any) (string, error) {
	if raw == nil {
		return "", nil
	}
	s, ok := raw.(string)
	if !ok {
		return "", fmt.Errorf("%s must be a string", field)
	}
	return s, nil
}

func parseOptionalEmailAddress(field string, raw any) (*mail.Address, error) {
	if raw == nil {
		return nil, nil
	}
	s, ok := raw.(string)
	if !ok {
		return nil, fmt.Errorf("%s must be a string", field)
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if containsCRLF(s) {
		return nil, fmt.Errorf("%s must not contain CR or LF characters", field)
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || containsCRLF(addr.String()) || containsCRLF(addr.Address) {
		return nil, fmt.Errorf("invalid %s email address %q", field, s)
	}
	return addr, nil
}

func parseEmailAddressList(field string, raw any) ([]*mail.Address, error) {
	if raw == nil {
		return nil, nil
	}
	var items []string
	switch v := raw.(type) {
	case string:
		if strings.TrimSpace(v) != "" {
			items = []string{v}
		}
	case []string:
		items = v
	case []any:
		items = make([]string, 0, len(v))
		for i, elem := range v {
			s, ok := elem.(string)
			if !ok {
				return nil, fmt.Errorf("%s[%d] must be a string", field, i)
			}
			items = append(items, s)
		}
	default:
		return nil, fmt.Errorf("%s must be a string or array of strings", field)
	}

	out := make([]*mail.Address, 0, len(items))
	for i, item := range items {
		s := strings.TrimSpace(item)
		if s == "" {
			return nil, fmt.Errorf("%s[%d] must not be empty", field, i)
		}
		if containsCRLF(s) {
			return nil, fmt.Errorf("%s[%d] must not contain CR or LF characters", field, i)
		}
		addr, err := mail.ParseAddress(s)
		if err != nil || containsCRLF(addr.String()) || containsCRLF(addr.Address) {
			return nil, fmt.Errorf("invalid %s email address %q", field, s)
		}
		out = append(out, addr)
	}
	return out, nil
}

func resolveEmailAttachments(ctx context.Context, app *core.App, raw any) ([]emailAttachment, error) {
	items, ok := raw.([]any)
	if !ok {
		return nil, errors.New("attachments must be an array of VNode IDs or paths")
	}
	if len(items) == 0 {
		return nil, nil
	}
	out := make([]emailAttachment, 0, len(items))
	var totalBytes int64
	for i, item := range items {
		id, slashPath, err := parseVnodeTargetArg(item)
		if err != nil {
			return nil, fmt.Errorf("attachments[%d]: %w", i, err)
		}
		info, err := resolveVnode(ctx, app, id, slashPath)
		if err != nil {
			return nil, fmt.Errorf("attachments[%d]: %w", i, err)
		}
		if info.IsDirectory {
			return nil, fmt.Errorf("attachments[%d]: cannot attach directory %q", i, info.SlashPath)
		}
		data, _, err := fsOpenNode(ctx, app, info.ID)
		if err != nil {
			return nil, fmt.Errorf("attachments[%d]: %w", i, err)
		}
		if int64(len(data)) > MaxUploadBytes {
			return nil, fmt.Errorf("attachments[%d] (%s): exceeds %d bytes", i, info.Name, MaxUploadBytes)
		}
		totalBytes += int64(len(data))
		if totalBytes > MaxUploadBytes {
			return nil, fmt.Errorf("total attachments size exceeds %d bytes", MaxUploadBytes)
		}
		out = append(out, emailAttachment{
			VNodeID:   info.ID,
			Name:      info.Name,
			SlashPath: info.SlashPath,
			MimeType:  detectAttachmentMimeType(info.Name, data),
			Size:      int64(len(data)),
			Data:      data,
		})
	}
	return out, nil
}

func detectAttachmentMimeType(name string, data []byte) string {
	if ext := path.Ext(name); ext != "" {
		if mt := mime.TypeByExtension(ext); mt != "" {
			if base, _, err := mime.ParseMediaType(mt); err == nil {
				return base
			}
			return mt
		}
	}
	if len(data) > 0 {
		if detected := http.DetectContentType(data); detected != "" {
			if base, _, err := mime.ParseMediaType(detected); err == nil {
				return base
			}
			return detected
		}
	}
	if utf8.Valid(data) {
		return "text/plain"
	}
	return "application/octet-stream"
}

func containsCRLF(s string) bool {
	return strings.ContainsAny(s, "\r\n")
}

func formatAddrStrings(addrs []*mail.Address) []string {
	if len(addrs) == 0 {
		return []string{}
	}
	out := make([]string, len(addrs))
	for i, a := range addrs {
		out[i] = a.String()
	}
	return out
}

func buildMIMEMessage(from *mail.Address, msg emailMessage) ([]byte, error) {
	if from == nil {
		return nil, errors.New("from address is required")
	}
	var buf bytes.Buffer
	writeHeader := func(k, v string) {
		buf.WriteString(k)
		buf.WriteString(": ")
		buf.WriteString(v)
		buf.WriteString("\r\n")
	}

	writeHeader("From", from.String())
	writeHeader("To", strings.Join(formatAddrStrings(msg.To), ", "))
	if len(msg.Cc) > 0 {
		writeHeader("Cc", strings.Join(formatAddrStrings(msg.Cc), ", "))
	}
	if msg.ReplyTo != nil {
		writeHeader("Reply-To", msg.ReplyTo.String())
	}
	writeHeader("Subject", mime.QEncoding.Encode("utf-8", msg.Subject))
	writeHeader("Date", time.Now().Format(time.RFC1123Z))
	domain := "lariv.local"
	if _, d, ok := strings.Cut(from.Address, "@"); ok && d != "" && !containsCRLF(d) {
		domain = d
	}
	writeHeader("Message-ID", fmt.Sprintf("<%s@%s>", uuid.NewString(), domain))
	writeHeader("MIME-Version", "1.0")

	hasText := strings.TrimSpace(msg.Body) != ""
	hasHTML := strings.TrimSpace(msg.HTML) != ""

	if len(msg.Attachments) == 0 {
		if hasText && hasHTML {
			if err := writeAlternativeBody(&buf, msg.Body, msg.HTML); err != nil {
				return nil, err
			}
		} else if hasHTML {
			writeHeader("Content-Type", "text/html; charset=utf-8")
			writeHeader("Content-Transfer-Encoding", "quoted-printable")
			buf.WriteString("\r\n")
			if err := writeQuotedPrintable(&buf, msg.HTML); err != nil {
				return nil, err
			}
		} else {
			writeHeader("Content-Type", "text/plain; charset=utf-8")
			writeHeader("Content-Transfer-Encoding", "quoted-printable")
			buf.WriteString("\r\n")
			if err := writeQuotedPrintable(&buf, msg.Body); err != nil {
				return nil, err
			}
		}
		return buf.Bytes(), nil
	}

	mixed := multipart.NewWriter(&buf)
	writeHeader("Content-Type", "multipart/mixed; boundary="+mixed.Boundary())
	buf.WriteString("\r\n")

	if hasText && hasHTML {
		var altBuf bytes.Buffer
		alt := multipart.NewWriter(&altBuf)
		hdr := make(textproto.MIMEHeader)
		hdr.Set("Content-Type", "multipart/alternative; boundary="+alt.Boundary())
		part, err := mixed.CreatePart(hdr)
		if err != nil {
			return nil, err
		}
		if err := writeAlternativeParts(alt, msg.Body, msg.HTML); err != nil {
			return nil, err
		}
		if err := alt.Close(); err != nil {
			return nil, err
		}
		if _, err := part.Write(altBuf.Bytes()); err != nil {
			return nil, err
		}
	} else if hasHTML {
		if err := writeTextPart(mixed, "text/html; charset=utf-8", msg.HTML); err != nil {
			return nil, err
		}
	} else {
		if err := writeTextPart(mixed, "text/plain; charset=utf-8", msg.Body); err != nil {
			return nil, err
		}
	}

	for _, att := range msg.Attachments {
		if err := writeAttachmentPart(mixed, att); err != nil {
			return nil, err
		}
	}
	if err := mixed.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeAlternativeBody(buf *bytes.Buffer, plain, htmlBody string) error {
	alt := multipart.NewWriter(buf)
	buf.WriteString("Content-Type: multipart/alternative; boundary=" + alt.Boundary() + "\r\n\r\n")
	if err := writeAlternativeParts(alt, plain, htmlBody); err != nil {
		return err
	}
	return alt.Close()
}

func writeAlternativeParts(w *multipart.Writer, plain, htmlBody string) error {
	if err := writeTextPart(w, "text/plain; charset=utf-8", plain); err != nil {
		return err
	}
	return writeTextPart(w, "text/html; charset=utf-8", htmlBody)
}

func writeTextPart(w *multipart.Writer, contentType, content string) error {
	hdr := make(textproto.MIMEHeader)
	hdr.Set("Content-Type", contentType)
	hdr.Set("Content-Transfer-Encoding", "quoted-printable")
	part, err := w.CreatePart(hdr)
	if err != nil {
		return err
	}
	return writeQuotedPrintable(part, content)
}

func writeAttachmentPart(w *multipart.Writer, att emailAttachment) error {
	name := strings.ReplaceAll(strings.ReplaceAll(att.Name, "\r", ""), "\n", "")
	if name == "" {
		name = fmt.Sprintf("attachment-%d", att.VNodeID)
	}
	baseMime := att.MimeType
	if baseMime == "" {
		baseMime = "application/octet-stream"
	}
	if parsed, _, err := mime.ParseMediaType(baseMime); err == nil {
		baseMime = parsed
	}
	ct := mime.FormatMediaType(baseMime, map[string]string{"name": name})
	if ct == "" {
		ct = "application/octet-stream"
	}
	cd := mime.FormatMediaType("attachment", map[string]string{"filename": name})
	if cd == "" {
		cd = "attachment"
	}
	hdr := make(textproto.MIMEHeader)
	hdr.Set("Content-Type", ct)
	hdr.Set("Content-Transfer-Encoding", "base64")
	hdr.Set("Content-Disposition", cd)
	part, err := w.CreatePart(hdr)
	if err != nil {
		return err
	}
	encoded := base64.StdEncoding.EncodeToString(att.Data)
	for len(encoded) > 76 {
		if _, err := part.Write([]byte(encoded[:76] + "\r\n")); err != nil {
			return err
		}
		encoded = encoded[76:]
	}
	if len(encoded) > 0 {
		if _, err := part.Write([]byte(encoded + "\r\n")); err != nil {
			return err
		}
	}
	return nil
}

func writeQuotedPrintable(w interface{ Write([]byte) (int, error) }, content string) error {
	qpw := quotedprintable.NewWriter(w)
	if _, err := qpw.Write([]byte(content)); err != nil {
		_ = qpw.Close()
		return err
	}
	return qpw.Close()
}

func sendSMTPMessage(prefs Preferences, from *mail.Address, msg emailMessage, raw []byte) error {
	host := strings.TrimSpace(prefs.SMTPHost)
	port := 25
	if rawPort := strings.TrimSpace(prefs.SMTPPort); rawPort != "" {
		parsed, err := strconv.Atoi(rawPort)
		if err != nil || parsed < 1 || parsed > 65535 {
			return fmt.Errorf("invalid SMTP port %q", rawPort)
		}
		port = parsed
	}

	addr := net.JoinHostPort(host, strconv.Itoa(port))
	var (
		conn net.Conn
		err  error
	)
	if port == 465 {
		dialer := &net.Dialer{Timeout: smtpTimeout}
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	} else {
		conn, err = net.DialTimeout("tcp", addr, smtpTimeout)
	}
	if err != nil {
		return fmt.Errorf("SMTP send failed: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(smtpTimeout))

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("SMTP send failed: %w", err)
	}
	defer client.Close()

	if port != 465 {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
				return fmt.Errorf("SMTP send failed: %w", err)
			}
		}
	}
	if prefs.SMTPUsername != "" {
		if err := client.Auth(smtp.PlainAuth("", prefs.SMTPUsername, prefs.SMTPPassword, host)); err != nil {
			return fmt.Errorf("SMTP send failed: %w", err)
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return fmt.Errorf("SMTP send failed: %w", err)
	}

	seen := map[string]struct{}{}
	for _, list := range [][]*mail.Address{msg.To, msg.Cc, msg.Bcc} {
		for _, rcpt := range list {
			key := strings.ToLower(rcpt.Address)
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			if err := client.Rcpt(rcpt.Address); err != nil {
				return fmt.Errorf("SMTP send failed: %w", err)
			}
		}
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP send failed: %w", err)
	}
	if _, err := writer.Write(raw); err != nil {
		_ = writer.Close()
		return fmt.Errorf("SMTP send failed: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("SMTP send failed: %w", err)
	}
	return client.Quit()
}
