package lib

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	hrholidays "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
	hrleaves "github.com/lariv-in/lariv/plugins/hr_leaves/lib"
)

// DayOvertimeResult is the computed overtime breakdown for one user on one civil date.
type DayOvertimeResult struct {
	DayType           hrholidays.DayType
	WorkedDuration    time.Duration
	ExpectedDuration  time.Duration
	OvertimeDuration  time.Duration
	UndertimeDuration time.Duration
	Multiplier        float64
	WeightedOvertime  time.Duration
	ProposedCO        float64
}

// quantizeOvertimeSegments floors each contiguous outside-shift segment to a
// multiple of minOvertime independently, dropping segments shorter than minOvertime.
func quantizeOvertimeSegments(segments []TimeInterval, minOvertime time.Duration) time.Duration {
	var ot time.Duration
	for _, iv := range segments {
		dur := iv.Duration()
		if dur <= 0 {
			continue
		}
		if minOvertime > 0 {
			if dur >= minOvertime {
				ot += (dur / minOvertime) * minOvertime
			}
		} else {
			ot += dur
		}
	}
	return ot
}

func scheduleExpectedHours(sched hrholidays.WorkSchedule) time.Duration {
	if sched.ExpectedHours != nil && *sched.ExpectedHours > 0 {
		return *sched.ExpectedHours
	}
	if sched.WorkStart != nil && sched.WorkEnd != nil {
		s := time.Date(2000, 1, 1, sched.WorkStart.Hour(), sched.WorkStart.Minute(), sched.WorkStart.Second(), 0, time.UTC)
		e := time.Date(2000, 1, 1, sched.WorkEnd.Hour(), sched.WorkEnd.Minute(), sched.WorkEnd.Second(), 0, time.UTC)
		if !e.After(s) {
			e = e.Add(24 * time.Hour)
		}
		return e.Sub(s)
	}
	return 0
}

// ComputeDayOvertime calculates working/holiday/weekend/off-day overtime for one resolved day.
func ComputeDayOvertime(
	day hrholidays.ResolvedDay,
	debouncedAtt []TimeInterval,
	minOvertime time.Duration,
	schedExpectedHours time.Duration,
) DayOvertimeResult {
	res := DayOvertimeResult{
		DayType:          day.DayType,
		WorkedDuration:   TotalDuration(debouncedAtt),
		ExpectedDuration: day.ExpectedHours,
		Multiplier:       day.OTMultiplier,
	}
	if res.Multiplier <= 0 {
		res.Multiplier = 1.0
	}

	var excused []TimeInterval
	for _, iv := range day.ExcusedIntervals {
		excused = append(excused, TimeInterval{Start: iv.Start, End: iv.End})
	}

	if !day.IsWorkingDay || day.ExpectedShift == nil {
		// Non-working day (weekend, holiday, off_day): all debounced attendance (minus paid_off) is outside expected working hours.
		otIntervals := SubtractIntervals(debouncedAtt, excused)
		res.OvertimeDuration = quantizeOvertimeSegments(otIntervals, minOvertime)
	} else {
		shift := TimeInterval{Start: day.ExpectedShift.Start, End: day.ExpectedShift.End}
		insideAtt := IntersectIntervals(debouncedAtt, []TimeInterval{shift})
		insideExcused := IntersectIntervals(excused, []TimeInterval{shift})
		effectiveShift := UnionIntervals(insideAtt, insideExcused)
		effDur := TotalDuration(effectiveShift)
		if day.ExpectedHours > 0 && effDur < day.ExpectedHours {
			res.UndertimeDuration = day.ExpectedHours - effDur
		}

		excluded := UnionIntervals([]TimeInterval{shift}, excused)
		outsideShift := SubtractIntervals(debouncedAtt, excluded)

		eligible := true
		if day.ExpectedHours > 0 && effDur < day.ExpectedHours {
			eligible = false
		}
		if eligible {
			res.OvertimeDuration = quantizeOvertimeSegments(outsideShift, minOvertime)
		}
	}

	if res.OvertimeDuration > 0 {
		res.WeightedOvertime = time.Duration(float64(res.OvertimeDuration) * res.Multiplier)
		expHours := schedExpectedHours
		if expHours <= 0 {
			expHours = day.ExpectedHours
		}
		if expHours > 0 {
			res.ProposedCO = float64(res.OvertimeDuration / expHours)
		}
	}
	return res
}

// DetectPendingOvertime scans closed attendances, resolves each day via hr_holidays,
// and upserts candidate overtime entries as 'pending' without crediting leaves automatically.
func DetectPendingOvertime(ctx context.Context, app *core.App, pool *pgxpool.Pool) (int, error) {
	if pool == nil {
		return 0, nil
	}
	prefs, err := loadOvertimePreferences(ctx, pool)
	if err != nil {
		return 0, err
	}
	var minOT, debounce time.Duration
	if prefs.MinimumOvertime != nil {
		minOT = *prefs.MinimumOvertime
	}
	if prefs.OvertimeDebounce != nil {
		debounce = *prefs.OvertimeDebounce
	}

	var resolveDay hrholidays.ResolveDayFunc
	var effSched hrholidays.EffectiveScheduleFunc
	if app != nil {
		resolveDay, _ = app.GetItem[hrholidays.ResolveDayFunc]("hr_holidays", "services", "resolve_day")
		effSched, _ = app.GetItem[hrholidays.EffectiveScheduleFunc]("hr_holidays", "services", "effective_schedule")
	}
	if resolveDay == nil {
		resolveDay = func(c context.Context, uid int64, d time.Time) (hrholidays.ResolvedDay, error) {
			return hrholidays.ResolveDay(c, pool, uid, d)
		}
	}

	empRows, err := pool.Query(ctx, `SELECT DISTINCT user_id FROM hr.hr_employees`)
	if err != nil {
		return 0, err
	}
	var userIDs []int64
	for empRows.Next() {
		var uid int64
		if err := empRows.Scan(&uid); err == nil {
			userIDs = append(userIDs, uid)
		}
	}
	empRows.Close()

	upserted := 0
	for _, uid := range userIDs {
		loc := time.UTC
		var schedExpHours time.Duration
		if effSched != nil {
			if sched, serr := effSched(ctx, uid); serr == nil {
				loc = sched.Location()
				schedExpHours = scheduleExpectedHours(sched)
			}
		} else if sched, serr := hrholidays.ResolveDay(ctx, pool, uid, time.Now()); serr == nil {
			if sched.Timezone != nil {
				loc = sched.Timezone
			}
			if sched.ExpectedHours > 0 {
				schedExpHours = sched.ExpectedHours
			}
		}

		attRows, err := pool.Query(ctx,
			`SELECT started_at, ended_at FROM hr.hr_attendances
			 WHERE user_id = $1 AND ended_at IS NOT NULL
			 ORDER BY started_at`, uid)
		if err != nil {
			return upserted, err
		}
		var allAtt []TimeInterval
		for attRows.Next() {
			var s, e time.Time
			if err := attRows.Scan(&s, &e); err == nil && e.After(s) {
				allAtt = append(allAtt, TimeInterval{Start: s, End: e})
			}
		}
		attRows.Close()
		if len(allAtt) == 0 {
			continue
		}

		debounced := DebounceIntervals(allAtt, debounce)
		byDate := map[string][]TimeInterval{}
		dateTimes := map[string]time.Time{}
		for _, iv := range debounced {
			dk := iv.Start.In(loc).Format("2006-01-02")
			byDate[dk] = append(byDate[dk], iv)
			if _, ok := dateTimes[dk]; !ok {
				dateTimes[dk] = iv.Start.In(loc)
			}
		}

		tx, err := pool.Begin(ctx)
		if err != nil {
			return upserted, err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.audit_disabled', 'true', true)`); err != nil {
			tx.Rollback(ctx)
			return upserted, err
		}

		var validDates []string
		for dk, ivs := range byDate {
			day, err := resolveDay(ctx, uid, dateTimes[dk])
			if err != nil {
				tx.Rollback(ctx)
				return upserted, err
			}
			res := ComputeDayOvertime(day, ivs, minOT, schedExpHours)
			if res.OvertimeDuration <= 0 {
				continue
			}
			validDates = append(validDates, dk)
			tag, err := tx.Exec(ctx, `
				INSERT INTO hr_overtime.hr_overtime_entries
				(created_at, updated_at, user_id, work_date, day_type, worked_duration, expected_duration,
				 overtime_duration, undertime_duration, multiplier, weighted_overtime, proposed_co, approved_co, status)
				VALUES (now(), now(), $1, $2::date, $3, $4, $5, $6, $7, $8, $9, $10, $10, 'pending')
				ON CONFLICT (user_id, work_date) DO UPDATE SET
					day_type = EXCLUDED.day_type,
					worked_duration = EXCLUDED.worked_duration,
					expected_duration = EXCLUDED.expected_duration,
					overtime_duration = EXCLUDED.overtime_duration,
					undertime_duration = EXCLUDED.undertime_duration,
					multiplier = EXCLUDED.multiplier,
					weighted_overtime = EXCLUDED.weighted_overtime,
					proposed_co = EXCLUDED.proposed_co,
					approved_co = EXCLUDED.proposed_co,
					updated_at = now()
				WHERE hr_overtime.hr_overtime_entries.status = 'pending'`,
				uid, dk, string(res.DayType),
				int64(res.WorkedDuration), int64(res.ExpectedDuration),
				int64(res.OvertimeDuration), int64(res.UndertimeDuration),
				res.Multiplier, int64(res.WeightedOvertime), res.ProposedCO)
			if err != nil {
				tx.Rollback(ctx)
				return upserted, err
			}
			if tag.RowsAffected() > 0 {
				upserted++
			}
		}

		// Delete only stale pending rows whose work_date no longer qualifies for overtime,
		// preserving existing row IDs so open detail/list links never 404 on background ticks.
		if len(validDates) == 0 {
			if _, err := tx.Exec(ctx, `DELETE FROM hr_overtime.hr_overtime_entries WHERE user_id = $1 AND status = 'pending'`, uid); err != nil {
				tx.Rollback(ctx)
				return upserted, err
			}
		} else {
			if _, err := tx.Exec(ctx, `DELETE FROM hr_overtime.hr_overtime_entries WHERE user_id = $1 AND status = 'pending' AND NOT (work_date = ANY($2::date[]))`, uid, validDates); err != nil {
				tx.Rollback(ctx)
				return upserted, err
			}
		}

		if err := tx.Commit(ctx); err != nil {
			return upserted, err
		}
	}
	return upserted, nil
}

// ApproveOvertimeEntry locks the pending ledger row, validates any non-negative
// coOverride, credits hr.LeaveCO via hr_leaves.services.credit_journal (falling
// back to hrleaves.CreditJournalByCode) when approvedCO > 0, and records the
// decision and journal_entry_id on hr_overtime.hr_overtime_entries.
func ApproveOvertimeEntry(ctx context.Context, app *core.App, pool *pgxpool.Pool, entryID, approverID int64, coOverride *float64, note string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var userID int64
	var workDate string
	var status string
	var proposedCO float64
	if err := tx.QueryRow(ctx,
		`SELECT user_id, to_char(work_date, 'YYYY-MM-DD'), status, proposed_co::double precision
		 FROM hr_overtime.hr_overtime_entries WHERE id = $1 FOR UPDATE`, entryID).
		Scan(&userID, &workDate, &status, &proposedCO); err != nil {
		return err
	}
	if status != "pending" {
		return &hr.ValidationError{Msg: "overtime entry is not pending"}
	}
	approvedCO := proposedCO
	if coOverride != nil {
		if *coOverride < 0 {
			return &hr.ValidationError{Msg: "CO days cannot be negative"}
		}
		approvedCO = *coOverride
	}

	var journalID *int64
	if approvedCO > 0 {
		var jID int64
		if app != nil {
			if fn, ok := app.GetItem[hrleaves.CreditJournalFunc]("hr_leaves", "services", "credit_journal"); ok && fn != nil {
				jID, err = fn(ctx, userID, hr.LeaveCO, approvedCO, fmt.Sprintf("Approved overtime (%s)", workDate))
				if err != nil {
					return err
				}
			}
		}
		if jID == 0 {
			jID, err = hrleaves.CreditJournalByCode(ctx, pool, userID, hr.LeaveCO, approvedCO, fmt.Sprintf("Approved overtime (%s)", workDate))
			if err != nil {
				return err
			}
		}
		journalID = &jID
	}

	if _, err := tx.Exec(ctx, `
		UPDATE hr_overtime.hr_overtime_entries
		SET status = 'approved', approved_co = $2, decided_by_id = $3, decided_at = now(), decision_note = $4, journal_entry_id = $5, updated_at = now()
		WHERE id = $1`,
		entryID, approvedCO, approverID, note, journalID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RejectOvertimeEntry transitions a pending ledger row to rejected with
// approved_co reset to 0, returning *hr.ValidationError if it is not pending.
func RejectOvertimeEntry(ctx context.Context, pool *pgxpool.Pool, entryID, rejectorID int64, note string) error {
	tag, err := pool.Exec(ctx, `
		UPDATE hr_overtime.hr_overtime_entries
		SET status = 'rejected', approved_co = 0, decided_by_id = $2, decided_at = now(), decision_note = $3, updated_at = now()
		WHERE id = $1 AND status = 'pending'`,
		entryID, rejectorID, note)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return &hr.ValidationError{Msg: "overtime entry is not pending"}
	}
	return nil
}

// RevokeOvertimeEntry deletes any linked hr_leaves journal entry and resets
// the ledger row to pending with approved_co restored to proposed_co.
func RevokeOvertimeEntry(ctx context.Context, app *core.App, pool *pgxpool.Pool, entryID int64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var journalID *int64
	if err := tx.QueryRow(ctx, `SELECT journal_entry_id FROM hr_overtime.hr_overtime_entries WHERE id = $1 FOR UPDATE`, entryID).Scan(&journalID); err != nil {
		return err
	}
	if journalID != nil && *journalID > 0 {
		if app != nil {
			if fn, ok := app.GetItem[hrleaves.DeleteJournalEntryFunc]("hr_leaves", "services", "delete_journal_entry"); ok && fn != nil {
				if err := fn(ctx, *journalID); err != nil {
					return err
				}
			} else {
				_, _ = tx.Exec(ctx, `DELETE FROM hr_leaves.hr_leave_journal WHERE id = $1`, *journalID)
			}
		} else {
			_, _ = tx.Exec(ctx, `DELETE FROM hr_leaves.hr_leave_journal WHERE id = $1`, *journalID)
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE hr_overtime.hr_overtime_entries
		SET status = 'pending', approved_co = proposed_co, decided_by_id = NULL, decided_at = NULL, decision_note = '', journal_entry_id = NULL, updated_at = now()
		WHERE id = $1`, entryID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
