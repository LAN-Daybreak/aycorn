package repos

import (
	"database/sql"
	"fmt"
	"regexp"
	"strings"
)

type rowScanner interface {
	Scan(...any) error
}

type sqlQuerier interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

type sqlExecer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

var (
	validIdentRe      = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
	validColumnExprRe = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*(\.[a-zA-Z_][a-zA-Z0-9_]*)?$`)
)

// mustIdent guards helpers that interpolate SQL table or column names.
// Callers must pass compile-time constants or service-whitelisted identifiers.
func mustIdent(name string) {
	if !validIdentRe.MatchString(name) {
		panic(fmt.Sprintf("repos: invalid SQL identifier %q", name))
	}
}

func mustColumnExpr(expr string) {
	if !validColumnExprRe.MatchString(expr) {
		panic(fmt.Sprintf("repos: invalid SQL column expression %q", expr))
	}
}

// queryRows always closes rows before returning; SQLite runs with
// SetMaxOpenConns(1), so unclosed rows deadlock subsequent queries.
// Always returns a non-nil slice so JSON responses serialize as [] rather than null.
func queryRows[T any](q sqlQuerier, scan func(rowScanner, *T) error, query string, args ...any) ([]T, error) {
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []T{}
	for rows.Next() {
		var item T
		if err := scan(rows, &item); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func queryOne[T any](q sqlQuerier, scan func(rowScanner, *T) error, query string, args ...any) (*T, error) {
	var item T
	if err := scan(q.QueryRow(query, args...), &item); err != nil {
		return nil, err
	}
	return &item, nil
}

func queryScalars[T any](q sqlQuerier, query string, args ...any) ([]T, error) {
	return queryRows(q, func(s rowScanner, v *T) error { return s.Scan(v) }, query, args...)
}

func execAffected(e sqlExecer, query string, args ...any) (int, error) {
	res, err := e.Exec(query, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

func execModified(e sqlExecer, query string, args ...any) (bool, error) {
	n, err := execAffected(e, query, args...)
	return n > 0, err
}

func execMustAffect(e sqlExecer, query string, args ...any) error {
	n, err := execAffected(e, query, args...)
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func execInsertID(e sqlExecer, query string, args ...any) (int64, error) {
	res, err := e.Exec(query, args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// withTx runs fn inside a transaction and rolls back on any error.
// Because SQLite uses SetMaxOpenConns(1), callbacks must execute all queries
// through tx and never through repo.DB (which would deadlock).
func withTx(db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func intIdPlaceholders(ids []int) (string, []any) {
	placeholders := strings.TrimRight(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return placeholders, args
}

// appendInClause interpolates col; callers must pass a compile-time constant column expression.
func appendInClause[T any](query string, args []any, col string, vals []T) (string, []any) {
	if len(vals) == 0 {
		return query, args
	}
	mustColumnExpr(col)
	query += " AND " + col + " IN (" + strings.TrimRight(strings.Repeat("?,", len(vals)), ",") + ")"
	for _, v := range vals {
		args = append(args, v)
	}
	return query, args
}

// updateManyFields interpolates table and field keys as SQL identifiers.
// Callers must pass a compile-time table name and service-whitelisted column keys.
func updateManyFields(db *sql.DB, table string, ids []int, fields map[string]any) (int, error) {
	return updateManyFieldsExec(db, table, ids, fields)
}

func updateManyFieldsExec(e sqlExecer, table string, ids []int, fields map[string]any) (int, error) {
	if len(ids) == 0 || len(fields) == 0 {
		return 0, nil
	}
	mustIdent(table)
	setParts := make([]string, 0, len(fields))
	setArgs := make([]any, 0, len(fields)+len(ids))
	for col, val := range fields {
		mustIdent(col)
		setParts = append(setParts, col+" = ?")
		setArgs = append(setArgs, val)
	}
	placeholders, idArgs := intIdPlaceholders(ids)
	query := "UPDATE " + table + " SET " + strings.Join(setParts, ", ") + " WHERE id IN (" + placeholders + ");"
	return execAffected(e, query, append(setArgs, idArgs...)...)
}

func deleteManyByID(e sqlExecer, table string, ids []int) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	mustIdent(table)
	placeholders, args := intIdPlaceholders(ids)
	return execAffected(e, "DELETE FROM "+table+" WHERE id IN ("+placeholders+");", args...)
}

// deleteManyWithTaskReassign atomically reassigns tasks referencing ids via mappings
// and deletes matching rows from table (guarded by a compile-time extraWhere predicate).
func deleteManyWithTaskReassign(db *sql.DB, table, taskCol, extraWhere string, ids []int, mappings map[int]int) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	mustIdent(table)
	mustIdent(taskCol)
	affected := 0
	err := withTx(db, func(tx *sql.Tx) error {
		stmt, err := tx.Prepare("UPDATE task SET " + taskCol + " = ? WHERE " + taskCol + " = ?;")
		if err != nil {
			return err
		}
		defer stmt.Close()
		for fromID, toID := range mappings {
			if _, err := stmt.Exec(toID, fromID); err != nil {
				return err
			}
		}
		placeholders, args := intIdPlaceholders(ids)
		affected, err = execAffected(tx, "DELETE FROM "+table+" WHERE id IN ("+placeholders+")"+extraWhere+";", args...)
		return err
	})
	if err != nil {
		return 0, err
	}
	return affected, nil
}

func reorderSortOrder(db *sql.DB, table string, ids []int) error {
	mustIdent(table)
	return withTx(db, func(tx *sql.Tx) error {
		for i, id := range ids {
			if _, err := tx.Exec("UPDATE "+table+" SET sortOrder = ? WHERE id = ?;", i, id); err != nil {
				return err
			}
		}
		return nil
	})
}
