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

// mayAddTaskUpdate allows the assignee, the user who created/assigned the task, or a superuser.
func mayAddTaskUpdate(actor usersLib.Actor, row taskRow) bool {
	return seesEveryTask(actor) || actor.UserID == row.AssignedToID || (row.CreatedByID > 0 && actor.UserID == row.CreatedByID)
}

// mayEditTaskUpdate allows a superuser or the user who created the update.
func mayEditTaskUpdate(actor usersLib.Actor, u TaskUpdate) bool {
	return seesEveryTask(actor) || (u.CreatedByID > 0 && actor.UserID == u.CreatedByID)
}
