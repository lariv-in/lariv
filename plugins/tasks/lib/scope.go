package lib

import (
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
