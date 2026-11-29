package lib

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDBMigrationAndRoundTrip(t *testing.T) {
	dsn := os.Getenv("LLM_ASSISTANT_TEST_DSN")
	if dsn == "" {
		t.Skipf("LLM_ASSISTANT_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	schema := fmt.Sprintf("llm_assistant_test_%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("CREATE SCHEMA: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
	}()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SET LOCAL search_path TO "+schema); err != nil {
		t.Fatal(err)
	}
	if err := createLLMAssistantUp(ctx, tx); err != nil {
		t.Fatalf("createLLMAssistantUp: %v", err)
	}
	if err := createLLMAssistantDown(ctx, tx); err != nil {
		t.Fatalf("createLLMAssistantDown: %v", err)
	}
	if err := createLLMAssistantUp(ctx, tx); err != nil {
		t.Fatalf("createLLMAssistantUp (second pass): %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}
