package lib

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ContextUsageView summarizes how full the model context window is.
type ContextUsageView struct {
	Used uint32
	Max  uint32
}

// NewContextUsageView creates a ContextUsageView, clamping Max to >= 1.
func NewContextUsageView(used, maxTokens uint32) ContextUsageView {
	if maxTokens == 0 {
		maxTokens = 1
	}
	return ContextUsageView{Used: used, Max: maxTokens}
}

// ContextUsagePayload returns a JSON-serializable context usage summary for WebSocket events.
func ContextUsagePayload(sessionID int64, used, maxTokens uint32) map[string]any {
	cu := NewContextUsageView(used, maxTokens)
	return map[string]any{
		"session_id": sessionID,
		"used":       FormatTokenCount(cu.Used),
		"max":        FormatTokenCount(cu.Max),
		"percent":    int(cu.Percent()),
		"class":      cu.ProgressClass(),
	}
}

// Percent returns the percentage filled (0..100).
func (c ContextUsageView) Percent() uint32 {
	maxT := uint64(c.Max)
	if maxT == 0 {
		maxT = 1
	}
	pct := (uint64(c.Used) * 100) / maxT
	if pct > 100 {
		return 100
	}
	return uint32(pct)
}

// AtOrOverThreshold reports whether fill >= threshold (clamped to 1..100).
func (c ContextUsageView) AtOrOverThreshold(threshold uint32) bool {
	if threshold < 1 {
		threshold = 1
	} else if threshold > 100 {
		threshold = 100
	}
	return c.Percent() >= threshold
}

// ProgressClass returns a CSS class hint based on fill percentage.
func (c ContextUsageView) ProgressClass() string {
	p := c.Percent()
	switch {
	case p >= 90:
		return "progress-error"
	case p >= 70:
		return "progress-warning"
	default:
		return "progress-success"
	}
}

// FormatTokenCount formats a token count compactly (e.g. 842, 1.2k, 12k, 1M, 1.5M).
func FormatTokenCount(n uint32) string {
	switch {
	case n >= 1_000_000:
		if n%1_000_000 == 0 {
			return fmt.Sprintf("%dM", n/1_000_000)
		}
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000.0)
	case n >= 10_000:
		return fmt.Sprintf("%dk", n/1000)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1000.0)
	default:
		return fmt.Sprintf("%d", n)
	}
}

// RecordTokenUsage inserts one billed token usage row for userID.
func RecordTokenUsage(ctx context.Context, pool *pgxpool.Pool, userID int64, model string, tokens int64) error {
	if pool == nil || userID <= 0 || tokens <= 0 {
		return nil
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO `+tableTokenUsage+` (user_id, used_at, model, tokens)
		VALUES ($1, now(), $2, $3)
	`, userID, model, tokens)
	return err
}

// UsageDayCell is one day in the Monday-first usage calendar.
type UsageDayCell struct {
	Day     int
	InMonth bool
	Tokens  int64
	Level   int // 0..4 intensity
}

// UsageMonthCalendar holds a Monday-first month grid of token totals.
type UsageMonthCalendar struct {
	Year        int
	Month       time.Month
	Label       string
	TotalTokens int64
	PrevYear    int
	PrevMonth   int
	NextYear    int
	NextMonth   int
	Weeks       [][]UsageDayCell
}

// LoadUsageCalendar builds a Monday-first month calendar of billed tokens for userID.
func LoadUsageCalendar(ctx context.Context, pool *pgxpool.Pool, userID int64, year int, month time.Month) (UsageMonthCalendar, error) {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	nextMonth := first.AddDate(0, 1, 0)
	prevMonth := first.AddDate(0, -1, 0)

	cal := UsageMonthCalendar{
		Year:      year,
		Month:     month,
		Label:     first.Format("January 2006"),
		PrevYear:  prevMonth.Year(),
		PrevMonth: int(prevMonth.Month()),
		NextYear:  nextMonth.Year(),
		NextMonth: int(nextMonth.Month()),
	}

	byDay := map[int]int64{}
	if pool != nil && userID > 0 {
		rows, err := pool.Query(ctx, `
			SELECT EXTRACT(DAY FROM used_at AT TIME ZONE 'UTC')::int AS d, COALESCE(SUM(tokens), 0)::bigint
			FROM `+tableTokenUsage+`
			WHERE user_id = $1 AND used_at >= $2 AND used_at < $3
			GROUP BY d
		`, userID, first, nextMonth)
		if err != nil {
			return cal, err
		}
		defer rows.Close()
		for rows.Next() {
			var d int
			var tok int64
			if err := rows.Scan(&d, &tok); err != nil {
				return cal, err
			}
			byDay[d] = tok
			cal.TotalTokens += tok
		}
		if err := rows.Err(); err != nil {
			return cal, err
		}
	}

	var maxDay int64
	for _, t := range byDay {
		if t > maxDay {
			maxDay = t
		}
	}

	// Monday = 0 .. Sunday = 6
	offset := (int(first.Weekday()) + 6) % 7
	daysInMonth := nextMonth.Add(-time.Second).Day()

	var week []UsageDayCell
	for range offset {
		week = append(week, UsageDayCell{})
	}
	for d := 1; d <= daysInMonth; d++ {
		tok := byDay[d]
		lvl := 0
		if tok > 0 && maxDay > 0 {
			ratio := float64(tok) / float64(maxDay)
			switch {
			case ratio >= 0.75:
				lvl = 4
			case ratio >= 0.50:
				lvl = 3
			case ratio >= 0.25:
				lvl = 2
			default:
				lvl = 1
			}
		}
		week = append(week, UsageDayCell{Day: d, InMonth: true, Tokens: tok, Level: lvl})
		if len(week) == 7 {
			cal.Weeks = append(cal.Weeks, week)
			week = nil
		}
	}
	if len(week) > 0 {
		for len(week) < 7 {
			week = append(week, UsageDayCell{})
		}
		cal.Weeks = append(cal.Weeks, week)
	}
	return cal, nil
}
