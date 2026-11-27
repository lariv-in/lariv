package lib

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const geminiFileCacheTTL = 47 * time.Hour

// EnsureGeminiFile returns a cached Gemini Files API URI for (vnodeID, content) or uploads it.
func EnsureGeminiFile(ctx context.Context, pool *pgxpool.Pool, client InteractionsClient, vnodeID int64, data []byte, mimeType, displayName string) (UploadedFile, error) {
	if client == nil {
		return UploadedFile{}, errors.New("Gemini client not available")
	}
	sum := sha256.Sum256(data)
	if pool != nil && vnodeID > 0 {
		var cached GeminiFileCache
		err := pool.QueryRow(ctx, `
			SELECT file_uri, file_name, mime_type, expires_at
			FROM `+tableGeminiFileCache+`
			WHERE vnode_id = $1 AND content_sha256 = $2
		`, vnodeID, sum[:]).Scan(&cached.FileURI, &cached.FileName, &cached.MimeType, &cached.ExpiresAt)
		if err == nil && cached.FileURI != "" {
			if cached.ExpiresAt == nil || cached.ExpiresAt.After(time.Now().Add(5*time.Minute)) {
				return UploadedFile{
					URI:      cached.FileURI,
					Name:     cached.FileName,
					MimeType: cached.MimeType,
				}, nil
			}
		} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return UploadedFile{}, err
		}
	}

	uploaded, err := client.UploadFile(ctx, data, mimeType, displayName)
	if err != nil {
		return UploadedFile{}, err
	}
	if pool != nil && vnodeID > 0 {
		exp := time.Now().UTC().Add(geminiFileCacheTTL)
		_, _ = pool.Exec(ctx, `
			INSERT INTO `+tableGeminiFileCache+` (vnode_id, content_sha256, file_uri, file_name, mime_type, display_name, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (vnode_id, content_sha256) DO UPDATE SET
				file_uri = EXCLUDED.file_uri,
				file_name = EXCLUDED.file_name,
				mime_type = EXCLUDED.mime_type,
				display_name = EXCLUDED.display_name,
				expires_at = EXCLUDED.expires_at,
				updated_at = now()
		`, vnodeID, sum[:], uploaded.URI, uploaded.Name, uploaded.MimeType, displayName, exp)
	}
	return uploaded, nil
}
