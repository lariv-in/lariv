package lib

import (
	"context"
	"log"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	hrholidays "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

const attendanceTimeoutPollInterval = 1 * time.Minute

// timeoutWorkerStarted ensures only one background poll goroutine runs per process even if Install or startup hooks fire twice.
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

// loadShiftDuration resolves the global shift duration via hr.services.get_preferences,
// falling back to a direct hr.hr_preferences query only when the service is absent.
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
// started_at + effective auto_timeout <= now.
func timeoutExpiredAttendances(ctx context.Context, app *core.App, pool *pgxpool.Pool, now time.Time) (int64, error) {
	if pool == nil {
		return 0, nil
	}
	fallbackDuration := loadShiftDuration(ctx, app, pool)
	var effFn hrholidays.EffectiveScheduleFunc
	if app != nil {
		effFn, _ = app.GetItem[hrholidays.EffectiveScheduleFunc]("hr_holidays", "services", "effective_schedule")
	}

	rows, err := pool.Query(ctx, `SELECT id, user_id, started_at FROM hr.hr_attendances WHERE ended_at IS NULL`)
	if err != nil {
		return 0, err
	}
	type openPunch struct {
		id        int64
		userID    int64
		startedAt time.Time
	}
	var open []openPunch
	for rows.Next() {
		var p openPunch
		if err := rows.Scan(&p.id, &p.userID, &p.startedAt); err != nil {
			rows.Close()
			return 0, err
		}
		open = append(open, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	var closed int64
	for _, p := range open {
		timeout := fallbackDuration
		if effFn != nil {
			if sched, serr := effFn(ctx, p.userID); serr == nil && sched.AutoTimeout != nil && *sched.AutoTimeout > 0 {
				timeout = *sched.AutoTimeout
			}
		}
		if timeout <= 0 {
			continue
		}
		if !p.startedAt.Add(timeout).After(now) {
			if _, err := pool.Exec(ctx, `UPDATE hr.hr_attendances SET ended_at = $1, updated_at = $1 WHERE id = $2 AND ended_at IS NULL`, now, p.id); err != nil {
				return closed, err
			}
			closed++
		}
	}
	return closed, nil
}
