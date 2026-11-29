package lib

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// validatePerson requires name, mobile, email.
func validatePerson(name, mobile, email string) error {
	if strings.TrimSpace(name) == "" {
		return &ValidationError{Msg: "name is required"}
	}
	if strings.TrimSpace(mobile) == "" {
		return &ValidationError{Msg: "mobile is required"}
	}
	if strings.TrimSpace(email) == "" {
		return &ValidationError{Msg: "email is required"}
	}
	return nil
}

func terminateEmployee(ctx context.Context, pool *pgxpool.Pool, employeeID int64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var userID int64
	var name, mobile, email string
	err = tx.QueryRow(ctx, `SELECT user_id, COALESCE(name,''), COALESCE(mobile,''), COALESCE(email,'') FROM hr.hr_employees WHERE id = $1`, employeeID).
		Scan(&userID, &name, &mobile, &email)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO hr.hr_ex_employees (created_at, user_id, name, mobile, email, terminated_at)
		VALUES (now(), $1, $2, $3, $4, now())`, userID, name, mobile, email); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM hr.hr_employees WHERE id = $1`, employeeID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
