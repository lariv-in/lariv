package lib

import (
	"context"
	"errors"
	"log"
	"sort"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// TimeInterval represents a half-open [Start, End) time interval.
type TimeInterval struct {
	Start time.Time
	End   time.Time
}

// Duration returns the length of iv, or zero if End is not after Start.
func (iv TimeInterval) Duration() time.Duration {
	if !iv.End.After(iv.Start) {
		return 0
	}
	return iv.End.Sub(iv.Start)
}

// DebounceIntervals sorts intervals by Start and merges consecutive intervals
// whose gap is at most debounce.
func DebounceIntervals(intervals []TimeInterval, debounce time.Duration) []TimeInterval {
	valid := make([]TimeInterval, 0, len(intervals))
	for _, iv := range intervals {
		if iv.End.After(iv.Start) {
			valid = append(valid, iv)
		}
	}
	if len(valid) == 0 {
		return nil
	}
	sort.Slice(valid, func(i, j int) bool {
		if valid[i].Start.Equal(valid[j].Start) {
			return valid[i].End.Before(valid[j].End)
		}
		return valid[i].Start.Before(valid[j].Start)
	})
	if debounce < 0 {
		debounce = 0
	}
	out := []TimeInterval{valid[0]}
	for _, cur := range valid[1:] {
		last := &out[len(out)-1]
		if !cur.Start.After(last.End.Add(debounce)) {
			if cur.End.After(last.End) {
				last.End = cur.End
			}
		} else {
			out = append(out, cur)
		}
	}
	return out
}

// SubtractIntervals returns base intervals with all sub intervals removed.
func SubtractIntervals(base []TimeInterval, sub []TimeInterval) []TimeInterval {
	cleanBase := DebounceIntervals(base, 0)
	cleanSub := DebounceIntervals(sub, 0)
	if len(cleanBase) == 0 || len(cleanSub) == 0 {
		return cleanBase
	}
	var out []TimeInterval
	j := 0
	for _, b := range cleanBase {
		curStart := b.Start
		for j < len(cleanSub) && !cleanSub[j].End.After(curStart) {
			j++
		}
		k := j
		for k < len(cleanSub) && cleanSub[k].Start.Before(b.End) {
			s := cleanSub[k]
			if s.Start.After(curStart) {
				out = append(out, TimeInterval{Start: curStart, End: s.Start})
			}
			if s.End.After(curStart) {
				curStart = s.End
			}
			if !curStart.Before(b.End) {
				break
			}
			k++
		}
		if curStart.Before(b.End) {
			out = append(out, TimeInterval{Start: curStart, End: b.End})
		}
	}
	return out
}

// IntersectIntervals returns the intersection of two interval lists.
func IntersectIntervals(a []TimeInterval, b []TimeInterval) []TimeInterval {
	ca := DebounceIntervals(a, 0)
	cb := DebounceIntervals(b, 0)
	var out []TimeInterval
	i, j := 0, 0
	for i < len(ca) && j < len(cb) {
		start := ca[i].Start
		if cb[j].Start.After(start) {
			start = cb[j].Start
		}
		end := ca[i].End
		if cb[j].End.Before(end) {
			end = cb[j].End
		}
		if end.After(start) {
			out = append(out, TimeInterval{Start: start, End: end})
		}
		if ca[i].End.Before(cb[j].End) {
			i++
		} else {
			j++
		}
	}
	return out
}

// UnionIntervals merges two interval lists into sorted disjoint intervals.
func UnionIntervals(a []TimeInterval, b []TimeInterval) []TimeInterval {
	combined := make([]TimeInterval, 0, len(a)+len(b))
	combined = append(combined, a...)
	combined = append(combined, b...)
	return DebounceIntervals(combined, 0)
}

// TotalDuration returns the total duration of disjoint intervals.
func TotalDuration(ivs []TimeInterval) time.Duration {
	var total time.Duration
	for _, iv := range ivs {
		total += iv.Duration()
	}
	return total
}

// OvertimeMetrics holds the calculated overtime breakdown for an employee.
type OvertimeMetrics struct {
	CountedOvertime time.Duration
	IgnoredOvertime time.Duration // signed: outside-shift attendance - shift absence
	COLeavesEarned  int64
	LastOvertimeEnd *time.Time
}

func shiftWindowForDate(day time.Time, workStart, workEnd *time.Time, loc *time.Location) (TimeInterval, bool) {
	if workStart == nil || workEnd == nil {
		return TimeInterval{}, false
	}
	if loc == nil {
		loc = time.UTC
	}
	d := day.In(loc)
	y, m, dd := d.Date()
	s := time.Date(y, m, dd, workStart.Hour(), workStart.Minute(), workStart.Second(), 0, loc)
	e := time.Date(y, m, dd, workEnd.Hour(), workEnd.Minute(), workEnd.Second(), 0, loc)
	if !e.After(s) {
		e = e.Add(24 * time.Hour)
	}
	return TimeInterval{Start: s, End: e}, true
}

// ComputeOvertimeMetrics computes CountedOvertime, IgnoredOvertime, and COLeavesEarned
// from closed attendances, global/user off-hours, employee shift settings, and overtime preferences.
func ComputeOvertimeMetrics(
	attendances []TimeInterval,
	offHours []TimeInterval,
	workStart, workEnd *time.Time,
	workingHours *time.Duration,
	minOvertime, debounce time.Duration,
	loc *time.Location,
) OvertimeMetrics {
	if loc == nil {
		loc = time.UTC
	}
	debounced := DebounceIntervals(attendances, debounce)
	if len(debounced) == 0 {
		return OvertimeMetrics{}
	}
	cleanOff := DebounceIntervals(offHours, 0)

	// Collect unique calendar days touched by debounced attendance.
	dayShifts := make(map[string]TimeInterval)
	var shifts []TimeInterval
	if workStart != nil && workEnd != nil {
		for _, iv := range debounced {
			cur := iv.Start.In(loc)
			end := iv.End.In(loc)
			curDay := time.Date(cur.Year(), cur.Month(), cur.Day(), 0, 0, 0, 0, loc)
			endDay := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, loc)
			for !curDay.After(endDay) {
				key := curDay.Format("2006-01-02")
				if _, exists := dayShifts[key]; !exists {
					if sw, ok := shiftWindowForDate(curDay, workStart, workEnd, loc); ok {
						dayShifts[key] = sw
						shifts = append(shifts, sw)
					}
				}
				curDay = curDay.AddDate(0, 0, 1)
			}
		}
		shifts = DebounceIntervals(shifts, 0)
	}

	// Attendance outside regular shift (off hours do not count as overtime).
	excluded := UnionIntervals(shifts, cleanOff)
	outsideShift := SubtractIntervals(debounced, excluded)

	// Absence from regular shift (off hours inside shift count toward proper shift, not absence).
	var totalAbsence time.Duration
	shiftEligible := make(map[string]bool, len(dayShifts))
	for key, sw := range dayShifts {
		insideAtt := IntersectIntervals(debounced, []TimeInterval{sw})
		insideOff := IntersectIntervals(cleanOff, []TimeInterval{sw})
		effective := UnionIntervals(insideAtt, insideOff)
		effDur := TotalDuration(effective)
		if effDur < sw.Duration() {
			totalAbsence += sw.Duration() - effDur
		}
		if workingHours != nil && *workingHours > 0 {
			shiftEligible[key] = effDur >= *workingHours
		} else {
			shiftEligible[key] = true
		}
	}

	ignored := TotalDuration(outsideShift) - totalAbsence

	var metrics OvertimeMetrics
	metrics.IgnoredOvertime = ignored
	if minOvertime <= 0 {
		return metrics
	}

	for _, iv := range outsideShift {
		// Check working_hours eligibility for the day of this overtime interval when a shift exists.
		if workingHours != nil && *workingHours > 0 && len(dayShifts) > 0 {
			d := iv.Start.In(loc)
			key := d.Format("2006-01-02")
			if _, hasShift := dayShifts[key]; hasShift && !shiftEligible[key] {
				continue
			}
		}
		chunks := int64(iv.Duration() / minOvertime)
		if chunks <= 0 {
			continue
		}
		metrics.COLeavesEarned += chunks
		metrics.CountedOvertime += time.Duration(chunks) * minOvertime
		endCopy := iv.End
		metrics.LastOvertimeEnd = &endCopy
	}
	return metrics
}

var coWorkerStarted atomic.Bool

// installCOWorker registers a ServeStartup hook guarded by coWorkerStarted so
// only one background goroutine polls DetectPendingOvertime every minute.
func installCOWorker(app *core.App) {
	httplib.RegisterServeStartup(app, func(a *core.App) error {
		pool, err := poolOf(a)
		if err != nil {
			return err
		}
		if !coWorkerStarted.CompareAndSwap(false, true) {
			return nil
		}
		go func() {
			log.Printf("hr_overtime: pending overtime detector started (approval-gated)")
			for {
				if _, err := DetectPendingOvertime(context.Background(), a, pool); err != nil && !errors.Is(err, pgx.ErrNoRows) {
					log.Printf("hr_overtime: pending overtime detection failed: %v", err)
				}
				time.Sleep(1 * time.Minute)
			}
		}()
		return nil
	})
}
