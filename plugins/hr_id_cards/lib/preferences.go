package lib

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	paseto "aidanwoods.dev/go-paseto"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

// Preferences holds the singleton ID card template, signing key, and signature preferences
// stored in row id=1 of hr_id_cards.hr_id_card_preferences.
type Preferences struct {
	// CardTemplate is an optional Go text/template producing Typst source for one card.
	CardTemplate string
	// LayoutTemplate is an optional Typst sheet layout template reading /args.json.
	LayoutTemplate string
	// SigningKey is a base64-encoded Ed25519 private key used to sign PASETO v4.public tokens.
	SigningKey string
	// SignatureVNodeID points to an optional authorized-signatory image in filesystem_nodes.
	SignatureVNodeID *int64
}

// ParseSigningKeyBase64 decodes a base64-encoded Ed25519 private key into a PASETO v4 secret key.
func ParseSigningKeyBase64(b64 string) (paseto.V4AsymmetricSecretKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return paseto.V4AsymmetricSecretKey{}, fmt.Errorf("ID card signing key must be valid base64: %w", err)
	}
	key, err := paseto.NewV4AsymmetricSecretKeyFromBytes(raw)
	if err != nil {
		return paseto.V4AsymmetricSecretKey{}, fmt.Errorf("ID card signing key must be a valid Ed25519 private key: %w", err)
	}
	return key, nil
}

// LoadPreferences loads the singleton ID card preferences row, returning empty defaults if absent.
func LoadPreferences(ctx context.Context, pool *pgxpool.Pool) (Preferences, error) {
	if pool == nil {
		return Preferences{}, nil
	}
	var cardTmpl, layoutTmpl, signingKey *string
	var signatureVNodeID *int64
	err := pool.QueryRow(ctx, `SELECT card_template, layout_template, signing_key, signature_vnode_id FROM hr_id_cards.hr_id_card_preferences WHERE id = 1`).
		Scan(&cardTmpl, &layoutTmpl, &signingKey, &signatureVNodeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Preferences{}, nil
	}
	if err != nil {
		return Preferences{}, err
	}
	var out Preferences
	if cardTmpl != nil {
		out.CardTemplate = *cardTmpl
	}
	if layoutTmpl != nil {
		out.LayoutTemplate = *layoutTmpl
	}
	if signingKey != nil {
		out.SigningKey = *signingKey
	}
	out.SignatureVNodeID = signatureVNodeID
	return out, nil
}

// SavePreferences persists template preferences and, when updateSigningKey is true,
// validates and persists the base64 Ed25519 signing key.
func SavePreferences(ctx context.Context, pool *pgxpool.Pool, p Preferences, updateSigningKey bool) error {
	if pool == nil {
		return errors.New("pg pool not found")
	}
	nullable := func(s string) *string {
		if strings.TrimSpace(s) == "" {
			return nil
		}
		trimmed := strings.TrimSpace(s)
		return &trimmed
	}
	if updateSigningKey {
		if trimmed := strings.TrimSpace(p.SigningKey); trimmed != "" {
			if _, err := ParseSigningKeyBase64(trimmed); err != nil {
				return err
			}
		}
		_, err := pool.Exec(ctx, `
			INSERT INTO hr_id_cards.hr_id_card_preferences (id, created_at, updated_at, card_template, layout_template, signing_key, signature_vnode_id)
			VALUES (1, now(), now(), $1, $2, $3, $4)
			ON CONFLICT (id) DO UPDATE SET
				card_template = EXCLUDED.card_template,
				layout_template = EXCLUDED.layout_template,
				signing_key = EXCLUDED.signing_key,
				signature_vnode_id = EXCLUDED.signature_vnode_id,
				updated_at = now()
		`, nullable(p.CardTemplate), nullable(p.LayoutTemplate), nullable(p.SigningKey), p.SignatureVNodeID)
		return err
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO hr_id_cards.hr_id_card_preferences (id, created_at, updated_at, card_template, layout_template, signature_vnode_id)
		VALUES (1, now(), now(), $1, $2, $3)
		ON CONFLICT (id) DO UPDATE SET
			card_template = EXCLUDED.card_template,
			layout_template = EXCLUDED.layout_template,
			signature_vnode_id = EXCLUDED.signature_vnode_id,
			updated_at = now()
	`, nullable(p.CardTemplate), nullable(p.LayoutTemplate), p.SignatureVNodeID)
	return err
}

// EnsureSigningKey returns the stored base64 Ed25519 private key, generating and
// persisting a new PASETO v4 asymmetric secret key if absent or invalid.
func EnsureSigningKey(ctx context.Context, pool *pgxpool.Pool) (paseto.V4AsymmetricSecretKey, string, error) {
	if pool == nil {
		return paseto.V4AsymmetricSecretKey{}, "", errors.New("pg pool not found")
	}
	var existing *string
	err := pool.QueryRow(ctx, `SELECT signing_key FROM hr_id_cards.hr_id_card_preferences WHERE id = 1`).Scan(&existing)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return paseto.V4AsymmetricSecretKey{}, "", err
	}
	if existing != nil && strings.TrimSpace(*existing) != "" {
		if k, parseErr := ParseSigningKeyBase64(*existing); parseErr == nil {
			return k, strings.TrimSpace(*existing), nil
		}
	}

	key := paseto.NewV4AsymmetricSecretKey()
	b64 := base64.StdEncoding.EncodeToString(key.ExportBytes())

	_, err = pool.Exec(ctx, `
		INSERT INTO hr_id_cards.hr_id_card_preferences (id, created_at, updated_at, signing_key)
		VALUES (1, now(), now(), $1)
		ON CONFLICT (id) DO UPDATE SET
			signing_key = EXCLUDED.signing_key,
			updated_at = now()
	`, b64)
	if err != nil {
		return paseto.V4AsymmetricSecretKey{}, "", err
	}
	return key, b64, nil
}

func poolOf(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("pg pool not found")
	}
	return pool, nil
}

func optID(raw string) *int64 {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return nil
	}
	return &id
}

func vnodeLabel(ctx context.Context, pool *pgxpool.Pool, id *int64) string {
	if pool == nil || id == nil || *id <= 0 {
		return ""
	}
	var name string
	if err := pool.QueryRow(ctx, `SELECT filesystem.decode_label(path) FROM filesystem.filesystem_nodes WHERE id = $1`, *id).Scan(&name); err != nil {
		return ""
	}
	return strings.TrimSpace(name)
}
