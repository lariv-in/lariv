package lib

import (
	"context"
	"log"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

const attendanceTimeoutPollInterval = 1 * time.Minute

var timeoutWorkerStarted atomic.Bool

func installTimeoutWorker(app *core.App) {
	httplib.RegisterServeStartup(app, func(a *core.App) error {
		pool, err := poolOf(a)
		if err != nil {
			return err
		}
		if !timeoutWorkerStarted.CompareAndSwap(false, true) {
			return nil
		}
		go func() {
			log.Printf("hr_attendance: auto-timeout worker started")
			for {
				if _, err := timeoutExpiredAttendances(context.Background(), a, pool, time.Now().UTC()); err != nil {
					log.Printf("hr_attendance: auto-timeout check failed: %v", err)
				}
				time.Sleep(attendanceTimeoutPollInterval)
			}
		}()
		return nil
	})
}

func loadShiftDuration(ctx context.Context, app *core.App, pool *pgxpool.Pool) time.Duration {
	if app != nil {
		if getPrefs, ok := app.GetItem[hr.GetPreferencesFunc]("hr", "services", "get_preferences"); ok && getPrefs != nil {
			prefs, err := getPrefs(ctx)
			if err == nil && prefs.ShiftDuration != nil && *prefs.ShiftDuration > 0 {
				return *prefs.ShiftDuration
			}
			if err == nil {
				return 0
			}
		}
	}
	if pool == nil {
		return 0
	}
	var nanos *int64
	if err := pool.QueryRow(ctx, `SELECT shift_duration FROM hr.hr_preferences WHERE id = 1`).Scan(&nanos); err != nil || nanos == nil {
		return 0
	}
	d := time.Duration(*nanos)
	if d <= 0 {
		return 0
	}
	return d
}

// timeoutExpiredAttendances sets ended_at = now on all open attendance rows where
// started_at + shift_duration <= now.
func timeoutExpiredAttendances(ctx context.Context, app *core.App, pool *pgxpool.Pool, now time.Time) (int64, error) {
	shiftDuration := loadShiftDuration(ctx, app, pool)
	if shiftDuration <= 0 {
		return 0, nil
	}
	cutoff := now.Add(-shiftDuration)
	tag, err := pool.Exec(ctx,
		`UPDATE hr.hr_attendances
		 SET ended_at = $1, updated_at = $1
		 WHERE ended_at IS NULL AND started_at <= $2`,
		now, cutoff,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
