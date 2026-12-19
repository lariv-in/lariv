package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	_ "embed"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

//go:embed js/subscribe.js
var subscribeJS string

//go:embed js/push_sw.js
var pushSWJS string

const (
	defaultVAPIDSubject = "mailto:tasks@localhost"
	vapidSingleton      = 1
	maxPayload          = 3000
	pushSWPath          = "/sw/tasks.js"
	pushSendTimeout     = 10 * time.Second
	pushDispatchTimeout = 30 * time.Second
)

var pushHTTPClient = &http.Client{Timeout: pushSendTimeout}

type pushHolder struct {
	mu       sync.Mutex
	settings PushSettings
	warned   atomic.Bool
}

func pushState(app *core.App) *pushHolder {
	if h, ok := app.GetItem[*pushHolder](busNamespace, "push"); ok && h != nil {
		return h
	}
	cfg, _ := app.GetItem[*TasksConfig]("config", "tasks")
	h := &pushHolder{settings: settingsFromConfig(cfg)}
	app.SetItem(h, busNamespace, "push")
	return h
}

func (h *pushHolder) current() PushSettings {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.settings
}

func (h *pushHolder) store(s PushSettings) {
	h.mu.Lock()
	h.settings = s
	h.mu.Unlock()
}

// ensureSettings resolves VAPID keys from in-memory config, then the singleton
// row in tasks.task_vapid_keys, generating and persisting a new keypair if absent.
func ensureSettings(ctx context.Context, pool *pgxpool.Pool, h *pushHolder) PushSettings {
	if h.current().enabled() {
		return h.current()
	}
	if stored, ok := loadVAPID(ctx, pool); ok {
		h.store(stored)
		return stored
	}
	subject := h.current().Subject
	if subject == "" {
		subject = defaultVAPIDSubject
	}
	privateKey, publicKey, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		log.Printf("tasks: generate vapid key: %v", err)
		return h.current()
	}
	generated := PushSettings{PublicKey: publicKey, PrivateKey: privateKey, Subject: subject}
	h.store(generated)
	if err := saveVAPID(ctx, pool, generated); err != nil {
		log.Printf("tasks: save vapid key: %v", err)
		if stored, ok := loadVAPID(ctx, pool); ok {
			h.store(stored)
			return stored
		}
	}
	return generated
}

func loadVAPID(ctx context.Context, pool *pgxpool.Pool) (PushSettings, bool) {
	var s PushSettings
	err := pool.QueryRow(ctx, `SELECT public_key, private_key, subject FROM tasks.task_vapid_keys WHERE singleton = $1`, vapidSingleton).
		Scan(&s.PublicKey, &s.PrivateKey, &s.Subject)
	if err != nil || !s.enabled() {
		return PushSettings{}, false
	}
	return s, true
}

func saveVAPID(ctx context.Context, pool *pgxpool.Pool, s PushSettings) error {
	now := time.Now().UTC()
	_, err := pool.Exec(ctx, `INSERT INTO tasks.task_vapid_keys
		(created_at, updated_at, singleton, public_key, private_key, subject)
		VALUES ($1, $1, $2, $3, $4, $5)`, now, vapidSingleton, s.PublicKey, s.PrivateKey, s.Subject)
	return err
}

func warnIfDisabled(h *pushHolder) {
	if h.current().enabled() || !h.warned.CompareAndSwap(false, true) {
		return
	}
	log.Printf("tasks: push disabled; set [tasks] vapidPublicKey, vapidPrivateKey, and vapidSubject")
}

func notifyTask(ctx context.Context, app *core.App, pool *pgxpool.Pool, row taskRow) {
	url := routePath(app, nameTaskDetail, itoa64(row.ID))
	notifyTarget(ctx, app, pool, row.Title, row.Description, row.Due, row.StatusID, row.AssignedToID, url)
}

func notifyPeriodicInstance(ctx context.Context, app *core.App, pool *pgxpool.Pool, row periodicInstanceRow) {
	url := routePath(app, namePeriodicInstanceDetail, itoa64(row.ID))
	notifyTarget(ctx, app, pool, row.Title, row.Description, row.Due, row.StatusID, row.AssignedToID, url)
}

func notifyTarget(ctx context.Context, app *core.App, pool *pgxpool.Pool, title, description string, due time.Time, statusID, assignedToID int64, url string) {
	if pool == nil {
		return
	}
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), pushDispatchTimeout)
		defer cancel()
		deliverNotification(bgCtx, app, pool, title, description, due, statusID, assignedToID, url)
	}()
}

func deliverNotification(ctx context.Context, app *core.App, pool *pgxpool.Pool, title, description string, due time.Time, statusID, assignedToID int64, url string) {
	h := pushState(app)
	settings := ensureSettings(ctx, pool, h)
	if !settings.enabled() {
		return
	}
	status, err := findStatus(ctx, pool, statusID)
	if err != nil {
		log.Printf("tasks: load status for push: %v", err)
		return
	}
	_, tz, err := userExists(ctx, pool, assignedToID)
	if err != nil {
		log.Printf("tasks: load assignee for push: %v", err)
		return
	}
	if url == "" {
		url = "/dashboard/tasks"
	}
	payload := notificationPayload(title, description, due, time.Now().UTC(), tz, status.Name, url)
	rows, err := pool.Query(ctx, `SELECT id, endpoint, p256dh, auth FROM tasks.task_push_subscriptions WHERE user_id = $1`, assignedToID)
	if err != nil {
		log.Printf("tasks: load push subscriptions: %v", err)
		return
	}
	defer rows.Close()
	type sub struct {
		id       int64
		endpoint string
		p256dh   string
		auth     string
	}
	var subs []sub
	for rows.Next() {
		var item sub
		if err := rows.Scan(&item.id, &item.endpoint, &item.p256dh, &item.auth); err != nil {
			log.Printf("tasks: scan push subscription: %v", err)
			return
		}
		subs = append(subs, item)
	}
	if err := rows.Err(); err != nil {
		log.Printf("tasks: list push subscriptions: %v", err)
		return
	}
	for _, item := range subs {
		gone, err := sendPush(item.endpoint, item.p256dh, item.auth, settings, payload)
		if err != nil {
			log.Printf("tasks: push send subscription %d: %v", item.id, err)
			continue
		}
		if gone {
			if _, err := pool.Exec(ctx, `DELETE FROM tasks.task_push_subscriptions WHERE id = $1`, item.id); err != nil {
				log.Printf("tasks: drop push subscription %d: %v", item.id, err)
			}
		}
	}
}

func sendPush(endpoint, p256dh, auth string, settings PushSettings, payload []byte) (bool, error) {
	resp, err := webpush.SendNotification(payload, &webpush.Subscription{
		Endpoint: endpoint,
		Keys:     webpush.Keys{P256dh: p256dh, Auth: auth},
	}, &webpush.Options{
		HTTPClient:      pushHTTPClient,
		Subscriber:      settings.Subject,
		VAPIDPublicKey:  settings.PublicKey,
		VAPIDPrivateKey: settings.PrivateKey,
		TTL:             60,
	})
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		return true, nil
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return false, nil
	}
	return false, fmt.Errorf("status %d", resp.StatusCode)
}

// notificationPayload marshals the Web Push JSON payload and shrinks the
// description on UTF-8 boundaries until the encoded payload fits within maxPayload bytes.
func notificationPayload(title, description string, due, now time.Time, timezone, status, url string) []byte {
	dueLabel := formatInZone(due, timezone)
	until := timeUntilDue(due, now)
	bodyDesc := description
	for {
		body := notificationBody(bodyDesc, dueLabel, until, status)
		raw, err := json.Marshal(map[string]string{"title": title, "body": body, "url": url})
		if err != nil {
			return []byte(`{"title":"Task"}`)
		}
		if len(raw) <= maxPayload || bodyDesc == "" {
			return raw
		}
		next := len(bodyDesc) - 64
		if next < 0 {
			next = 0
		}
		for next > 0 && !utf8Start(bodyDesc[next]) {
			next--
		}
		bodyDesc = strings.TrimRight(bodyDesc[:next], " \n\t")
		if bodyDesc != "" {
			bodyDesc += "…"
		}
	}
}

func utf8Start(b byte) bool { return b&0xC0 != 0x80 }

func notificationBody(description, dueLabel, until, status string) string {
	lines := make([]string, 0, 4)
	if description != "" {
		lines = append(lines, description, "")
	}
	lines = append(lines, "Due: "+dueLabel, until, "Status: "+status)
	return strings.Join(lines, "\n")
}

func installPush(app *core.App) error {
	if err := httplib.Register(app, "lariv.tasks.push_head", httplib.HTMLFragFunc(renderPushHead)); err != nil {
		return err
	}
	if err := webcomponents.AddHeadNode(app, webcomponents.HeadNode{Key: "tasks.push", Order: 40, Fragment: "lariv.tasks.push_head"}); err != nil {
		return err
	}
	reg, ok := app.GetItem[func(string, string, int) error]("pwa", "services", "register_sw")
	if !ok || reg == nil {
		return errors.New("pwa.services.register_sw not found; is lariv.pwa installed?")
	}
	return reg(pushSWPath, pushSWJS, 10)
}

func renderPushHead(app *core.App, _ context.Context) templ.Component {
	vapid := routePath(app, namePushVAPID)
	sub := routePath(app, namePushSubscribe)
	script := subscribeJS
	script = strings.ReplaceAll(script, "__VAPID_URL__", mustJSON(vapid))
	script = strings.ReplaceAll(script, "__SUBSCRIBE_URL__", mustJSON(sub))
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, "<script>"+script+"</script>")
		return err
	})
}

func mustJSON(v string) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return `""`
	}
	return string(raw)
}
