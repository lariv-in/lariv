package lib

import (
	"math"

	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func seesEveryTask(actor usersLib.Actor) bool {
	return actor.Superuser
}

// maySetStatus allows a superuser or the assignee to change a task's status.
func maySetStatus(actor usersLib.Actor, assignedToID int64) bool {
	return seesEveryTask(actor) || actor.UserID == assignedToID
}

// mayEditTask rejects the edit form when the actor is the assignee, including a
// superuser who is assigned to the task.
func mayEditTask(actor usersLib.Actor, assignedToID int64) bool {
	return actor.UserID != assignedToID
}

func steppedPriority(current int32, direction string) (int32, bool) {
	switch direction {
	case "up", "increase":
		if current == math.MaxInt32 {
			return current, true
		}
		return current + 1, true
	case "down", "decrease":
		if current == math.MinInt32 {
			return current, true
		}
		return current - 1, true
	default:
		return 0, false
	}
}
