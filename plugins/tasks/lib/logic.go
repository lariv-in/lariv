package lib

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const descriptionPreview = 80

// taskSnapshot is the subset of a task compared when writing an activity log.
type taskSnapshot struct {
	Title        string
	Description  string
	AssignedToID int64
	StatusID     int64
	ParentID     int64
	Priority     int32
	Due          time.Time
}

type changeLabels struct {
	AssignedBefore string
	AssignedAfter  string
	StatusBefore   string
	StatusAfter    string
	DueBefore      string
	DueAfter       string
	ParentBefore   string
	ParentAfter    string
}

// summarizeTaskChanges formats human-readable diff lines for an activity log.
// It omits the due-date line when the formatted local labels are unchanged.
func summarizeTaskChanges(before, after taskSnapshot, labels changeLabels) string {
	lines := make([]string, 0, 6)
	if before.Title != after.Title {
		lines = append(lines, fmt.Sprintf("Title changed from %s to %s.", quote(before.Title), quote(after.Title)))
	}
	if before.Description != after.Description {
		lines = append(lines, fmt.Sprintf("Description changed from %s to %s.", quote(previewText(before.Description)), quote(previewText(after.Description))))
	}
	if before.AssignedToID != after.AssignedToID {
		lines = append(lines, fmt.Sprintf("Assigned to changed from %s to %s.", labels.AssignedBefore, labels.AssignedAfter))
	}
	if before.StatusID != after.StatusID {
		lines = append(lines, fmt.Sprintf("Status changed from %s to %s.", labels.StatusBefore, labels.StatusAfter))
	}
	if before.Priority != after.Priority {
		lines = append(lines, fmt.Sprintf("Priority changed from %d to %d.", before.Priority, after.Priority))
	}
	if before.ParentID != after.ParentID {
		lines = append(lines, fmt.Sprintf("Parent changed from %s to %s.", labels.ParentBefore, labels.ParentAfter))
	}
	if !before.Due.Equal(after.Due) && labels.DueBefore != labels.DueAfter {
		lines = append(lines, fmt.Sprintf("Due date changed from %s to %s.", labels.DueBefore, labels.DueAfter))
	}
	return strings.Join(lines, "\n")
}

func quote(value string) string {
	return `"` + value + `"`
}

// previewText truncates value on a UTF-8 rune boundary at descriptionPreview runes.
func previewText(value string) string {
	if utf8.RuneCountInString(value) <= descriptionPreview {
		return value
	}
	count := 0
	for i := range value {
		if count == descriptionPreview {
			return value[:i] + "…"
		}
		count++
	}
	return value
}

func labelOrID(label string, id int64) string {
	if strings.TrimSpace(label) == "" {
		return fmt.Sprintf("#%d", id)
	}
	return label
}

func parentChangeLabel(label string, id int64) string {
	if strings.TrimSpace(label) != "" {
		return label
	}
	if id > 0 {
		return fmt.Sprintf("#%d", id)
	}
	return "(none)"
}
