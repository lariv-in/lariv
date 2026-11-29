package lib

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// managedApplicantIDs returns users whose employee.manager_id = managerID (manager matches users.id).
func managedApplicantIDs(ctx context.Context, pool *pgxpool.Pool, managerID int64) ([]int64, error) {
	rows, err := pool.Query(ctx, `SELECT user_id FROM hr.hr_employees WHERE manager_id = $1`, managerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func userIsLeaveManager(ctx context.Context, pool *pgxpool.Pool, userID int64) (bool, error) {
	var n int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM hr.hr_employees WHERE manager_id = $1`, userID).Scan(&n)
	return n > 0, err
}

// employeeManagerID returns the manager for a given applicant/user id, if any.
func employeeManagerID(ctx context.Context, pool *pgxpool.Pool, userID int64) (*int64, error) {
	var mgr *int64
	err := pool.QueryRow(ctx, `SELECT manager_id FROM hr.hr_employees WHERE user_id = $1 ORDER BY id LIMIT 1`, userID).Scan(&mgr)
	if err != nil {
		return nil, err
	}
	return mgr, nil
}

// actorMayApprove reports whether actor may approve leave/overtime for target user.
func actorMayApprove(ctx context.Context, pool *pgxpool.Pool, actor usersLib.Actor, targetUserID int64) bool {
	if actor.Superuser {
		return true
	}
	mgr, err := employeeManagerID(ctx, pool, targetUserID)
	if err != nil || mgr == nil {
		return false
	}
	return *mgr == actor.UserID
}
