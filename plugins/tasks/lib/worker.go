package lib

import (
	"context"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	pollInterval       = 30 * time.Second
	maxPeriodicCatchUp = 1000
)

var workerStarted atomic.Bool

// installWorker schedules the periodic catch-up poller on HTTP server startup.
// workerStarted ensures at most one background goroutine runs per process.
func installWorker(app *core.App) {
	httplib.RegisterServeStartup(app, func(a *core.App) error {
		pool, err := poolFrom(a)
		if err != nil {
			return err
		}
		h := pushState(a)
		_ = ensureSettings(context.Background(), pool, h)
		warnIfDisabled(h)
		if !workerStarted.CompareAndSwap(false, true) {
			return nil
		}
		go func() {
			log.Printf("tasks: periodic worker started")
			for {
				if err := pollPeriodic(context.Background(), a, pool); err != nil {
					log.Printf("tasks: periodic poll: %v", err)
				}
				time.Sleep(pollInterval)
			}
		}()
		return nil
	})
}

func pollPeriodic(ctx context.Context, app *core.App, pool *pgxpool.Pool) error {
	rows, err := listPeriodic(ctx, pool, usersLib.Actor{Superuser: true, UserID: 1})
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, row := range rows {
		if row.Due.After(now) && !isDue(row.LastAdded, row.Frequency, now) {
			continue
		}
		if err := catchUpPeriodic(ctx, app, pool, row.ID, now); err != nil {
			log.Printf("tasks: periodic task %d: %v", row.ID, err)
		}
	}
	return nil
}

// catchUpPeriodic locks the periodic_tasks row FOR UPDATE and materializes all
// missed intervals up to now (capped at maxPeriodicCatchUp) in a single transaction.
func catchUpPeriodic(ctx context.Context, app *core.App, pool *pgxpool.Pool, id int64, now time.Time) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var row periodicRow
	var parentID *int64
	err = tx.QueryRow(ctx, `SELECT id, title, description, assigned_to_id, status_id, parent_id, priority, due_datetime, frequency, last_added_at
		FROM tasks.periodic_tasks WHERE id = $1 FOR UPDATE`, id).
		Scan(&row.ID, &row.Title, &row.Description, &row.AssignedToID, &row.StatusID, &parentID, &row.Priority, &row.Due, &row.Frequency, &row.LastAdded)
	if err != nil {
		return err
	}
	if parentID != nil {
		row.ParentID = *parentID
	}
	if row.Frequency <= 0 {
		return nil
	}

	var created []periodicInstanceRow
	for !row.Due.After(now) || isDue(row.LastAdded, row.Frequency, now) {
		if len(created) >= maxPeriodicCatchUp {
			return ValidationError{Message: fmt.Sprintf("periodic catch-up exceeds %d instances", maxPeriodicCatchUp)}
		}
		nextDue, ok := addFrequency(row.Due, row.Frequency)
		if !ok {
			log.Printf("tasks: periodic task %d frequency does not fit on the due datetime", row.ID)
			break
		}
		var nextLast time.Time
		if !row.Due.After(now) {
			nextLast = row.Due
		} else {
			nextLast, ok = addFrequency(row.LastAdded, row.Frequency)
			if !ok {
				break
			}
		}
		inst, err := insertPeriodicInstanceTx(ctx, tx, periodicInstanceWrite{
			PeriodicTaskID: row.ID,
			Title:          row.Title,
			Description:    row.Description,
			AssignedToID:   row.AssignedToID,
			StatusID:       row.StatusID,
			ParentID:       row.ParentID,
			Priority:       row.Priority,
			Due:            row.Due,
		})
		if err != nil {
			return err
		}
		created = append(created, inst)
		row.Due = nextDue
		row.LastAdded = nextLast
	}

	if len(created) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE tasks.periodic_tasks
		SET last_added_at = $2, due_datetime = $3, updated_at = $4
		WHERE id = $1`, row.ID, row.LastAdded, row.Due, now); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	for _, inst := range created {
		log.Printf("tasks: created periodic task instance %d from periodic task %d", inst.ID, row.ID)
		notifyPeriodicInstance(ctx, app, pool, inst)
	}
	return nil
}

// materializePeriodic advances a periodic task by a single interval using an
// optimistic last_added_at guard; pollPeriodic uses catchUpPeriodic instead.
func materializePeriodic(ctx context.Context, app *core.App, pool *pgxpool.Pool, row periodicRow, now time.Time) error {
	nextLast, ok := addFrequency(row.LastAdded, row.Frequency)
	if !ok {
		return nil
	}
	nextDue, ok := addFrequency(row.Due, row.Frequency)
	if !ok {
		log.Printf("tasks: periodic task %d frequency does not fit on the due datetime", row.ID)
		return nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE tasks.periodic_tasks
		SET last_added_at = $2, due_datetime = $3, updated_at = $4
		WHERE id = $1 AND last_added_at = $5`, row.ID, nextLast, nextDue, now, row.LastAdded)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	created, err := insertPeriodicInstanceTx(ctx, tx, periodicInstanceWrite{
		PeriodicTaskID: row.ID,
		Title:          row.Title,
		Description:    row.Description,
		AssignedToID:   row.AssignedToID,
		StatusID:       row.StatusID,
		ParentID:       row.ParentID,
		Priority:       row.Priority,
		Due:            row.Due,
	})
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	log.Printf("tasks: created periodic task instance %d from periodic task %d", created.ID, row.ID)
	notifyPeriodicInstance(ctx, app, pool, created)
	return nil
}
