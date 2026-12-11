package lib

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// LeaveCO is the compensatory-off leave type.
const LeaveCO = "co"

func leaveJournalBalances(ctx context.Context, pool *pgxpool.Pool, userID int64) (map[string]int64, error) {
	rows, err := pool.Query(ctx, `SELECT leave_type, COALESCE(sum(amount),0) FROM hr.hr_leave_journal WHERE user_id = $1 GROUP BY leave_type`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var t string
		var amt int64
		if err := rows.Scan(&t, &amt); err != nil {
			return nil, err
		}
		out[t] = amt
	}
	return out, rows.Err()
}

// approveLeave inserts approval + journal(-1) in a transaction.
func approveLeave(ctx context.Context, pool *pgxpool.Pool, applicationID, approverID int64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := ensurePendingLeave(ctx, tx, applicationID); err != nil {
		return err
	}
	var appliedBy int64
	var leaveType string
	if err := tx.QueryRow(ctx, `SELECT applied_by_id, leave_type FROM hr.hr_leave_applications WHERE id = $1`, applicationID).Scan(&appliedBy, &leaveType); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO hr.hr_approved_leaves (created_at, leave_application_id, approved_by_id, approved_at) VALUES (now(), $1, $2, now())`, applicationID, approverID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO hr.hr_leave_journal (created_at, user_id, datetime, leave_type, amount) VALUES (now(), $1, now(), $2, $3)`, appliedBy, leaveType, JournalOnApprove); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func revokeApproval(ctx context.Context, pool *pgxpool.Pool, applicationID int64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var appliedBy int64
	var leaveType string
	if err := tx.QueryRow(ctx, `SELECT applied_by_id, leave_type FROM hr.hr_leave_applications WHERE id = $1`, applicationID).Scan(&appliedBy, &leaveType); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM hr.hr_approved_leaves WHERE leave_application_id = $1`, applicationID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO hr.hr_leave_journal (created_at, user_id, datetime, leave_type, amount) VALUES (now(), $1, now(), $2, $3)`, appliedBy, leaveType, JournalOnRelease); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func ensurePendingLeave(ctx context.Context, tx pgx.Tx, applicationID int64) error {
	var approved, rejected int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM hr.hr_approved_leaves WHERE leave_application_id = $1`, applicationID).Scan(&approved); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM hr.hr_rejected_leaves WHERE leave_application_id = $1`, applicationID).Scan(&rejected); err != nil {
		return err
	}
	if approved > 0 || rejected > 0 {
		return &ValidationError{Msg: "leave application is not pending"}
	}
	return nil
}

func rejectLeave(ctx context.Context, pool *pgxpool.Pool, applicationID, rejectedBy int64, reason *string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := ensurePendingLeave(ctx, tx, applicationID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO hr.hr_rejected_leaves (created_at, leave_application_id, rejected_by_id, rejected_at, reason) VALUES (now(), $1, $2, now(), $3)`, applicationID, rejectedBy, reason); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func revokeRejection(ctx context.Context, pool *pgxpool.Pool, applicationID int64) error {
	_, err := pool.Exec(ctx, `DELETE FROM hr.hr_rejected_leaves WHERE leave_application_id = $1`, applicationID)
	return err
}
