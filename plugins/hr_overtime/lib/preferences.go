package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	"github.com/lariv-in/lariv/plugins/hr_overtime/lib/fragments"
)

// OvertimePreferences holds the singleton hr_overtime_preferences row (id=1).
// COHoursPerDay and AllowHalfCO are read by loadOvertimePreferences, though
// saveOvertimePreferences and OvertimePreferencesSection currently persist and
// render MinimumOvertime, OvertimeDebounce, and HourlyRateExpression.
type OvertimePreferences struct {
	MinimumOvertime      *time.Duration
	OvertimeDebounce     *time.Duration
	COHoursPerDay        *time.Duration
	AllowHalfCO          bool
	HourlyRateExpression string
}

func loadOvertimePreferences(ctx context.Context, pool *pgxpool.Pool) (OvertimePreferences, error) {
	var minNanos, debNanos, coNanos *int64
	var allowHalf bool
	var rateExpr string
	err := pool.QueryRow(ctx,
		`SELECT minimum_overtime, overtime_debounce, co_hours_per_day, allow_half_co, COALESCE(hourly_rate_expression, '') FROM hr_overtime.hr_overtime_preferences WHERE id = 1`).
		Scan(&minNanos, &debNanos, &coNanos, &allowHalf, &rateExpr)
	if errors.Is(err, pgx.ErrNoRows) {
		return OvertimePreferences{}, nil
	}
	if err != nil {
		return OvertimePreferences{}, err
	}
	out := OvertimePreferences{AllowHalfCO: allowHalf, HourlyRateExpression: strings.TrimSpace(rateExpr)}
	if minNanos != nil {
		d := time.Duration(*minNanos)
		out.MinimumOvertime = &d
	}
	if debNanos != nil {
		d := time.Duration(*debNanos)
		out.OvertimeDebounce = &d
	}
	if coNanos != nil {
		d := time.Duration(*coNanos)
		out.COHoursPerDay = &d
	}
	return out, nil
}

func saveOvertimePreferences(ctx context.Context, pool *pgxpool.Pool, p OvertimePreferences) error {
	var minNanos, debNanos *int64
	if p.MinimumOvertime != nil {
		if *p.MinimumOvertime <= 0 {
			return fmt.Errorf("minimum overtime time must be greater than zero")
		}
		v := int64(*p.MinimumOvertime)
		minNanos = &v
	}
	if p.OvertimeDebounce != nil {
		if *p.OvertimeDebounce < 0 {
			return fmt.Errorf("overtime debounce time cannot be negative")
		}
		v := int64(*p.OvertimeDebounce)
		debNanos = &v
	}
	rateExpr := strings.TrimSpace(p.HourlyRateExpression)
	if err := ValidateHourlyRateExprSyntax(rateExpr); err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO hr_overtime.hr_overtime_preferences (id, created_at) VALUES (1, now()) ON CONFLICT (id) DO NOTHING`); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE hr_overtime.hr_overtime_preferences SET minimum_overtime = $1, overtime_debounce = $2, hourly_rate_expression = $3, updated_at = now() WHERE id = 1`,
		minNanos, debNanos, rateExpr)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func parseDurationField(raw string, allowZero bool) (*time.Duration, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return nil, fmt.Errorf("invalid duration %q (e.g. 2h, 15m)", s)
	}
	if allowZero {
		if d < 0 {
			return nil, fmt.Errorf("duration cannot be negative")
		}
	} else if d <= 0 {
		return nil, fmt.Errorf("duration must be greater than zero")
	}
	return &d, nil
}

func formatDurationField(d *time.Duration) string {
	if d == nil || *d < 0 {
		return ""
	}
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}

func installPreferencesAddon(app *core.App) {
	hr.RegisterPreferencesAddon(app, hr.PreferencesAddon{
		ID:    "overtime",
		Order: 50,
		Title: "Overtime",
		Render: func(app *core.App, ctx context.Context) templ.Component {
			pool, err := poolOf(app)
			if err != nil {
				return nil
			}
			prefs, _ := loadOvertimePreferences(ctx, pool)
			return fragments.OvertimePreferencesSection(fragments.OvertimePreferencesView{
				MinimumOvertime:      formatDurationField(prefs.MinimumOvertime),
				OvertimeDebounce:     formatDurationField(prefs.OvertimeDebounce),
				HourlyRateExpression: prefs.HourlyRateExpression,
			})
		},
		Save: func(app *core.App, ctx context.Context, values map[string][]string) error {
			pool, err := poolOf(app)
			if err != nil {
				return err
			}
			firstVal := func(k string) string {
				if vs := values[k]; len(vs) > 0 {
					return vs[0]
				}
				return ""
			}
			minDur, err := parseDurationField(firstVal("overtime_minimum_time"), false)
			if err != nil {
				return fmt.Errorf("minimum overtime time: %w", err)
			}
			debDur, err := parseDurationField(firstVal("overtime_debounce_time"), true)
			if err != nil {
				return fmt.Errorf("overtime debounce time: %w", err)
			}
			return saveOvertimePreferences(ctx, pool, OvertimePreferences{
				MinimumOvertime:      minDur,
				OvertimeDebounce:     debDur,
				HourlyRateExpression: firstVal("overtime_hourly_rate_expression"),
			})
		},
	})
}
