package store

import (
	"context"
	"database/sql"
	"time"
)

// EndReason is how a launch ended.
type EndReason string

// How launches end.
const (
	EndExited  EndReason = "exited"  // the app quit on its own
	EndStopped EndReason = "stopped" // Stop was pressed
	EndCrashed EndReason = "crashed" // it exited with an error, or before it was ready
	EndLost    EndReason = "lost"    // Cubby quit without stopping it
)

// Session is one launch of an app.
type Session struct {
	ID        int64
	AppID     string
	VersionID int64 // 0 once that version has been removed
	PID       int   // 0 for static sites, which Cubby serves itself
	Port      int
	StartedAt time.Time
	// ProcessStartedAt is the OS's record of when the process started, used
	// to recognize it after a hard quit. Zero if unknown.
	ProcessStartedAt time.Time
	LogPath          string

	// Set once the launch ends.
	EndedAt    time.Time
	ExitCode   *int
	EndReason  EndReason
	StderrTail string
}

// StartSession records a launch and returns its ID.
func (s *Store) StartSession(ctx context.Context, sess Session) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (app_id, version_id, pid, port, started_at, process_started_at, log_path)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		sess.AppID, sess.VersionID, nullInt(sess.PID), nullInt(sess.Port), sess.StartedAt.UnixMilli(),
		nullTime(sess.ProcessStartedAt), nullString(sess.LogPath))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// EndSession records how a launch ended.
func (s *Store) EndSession(ctx context.Context, id int64, endedAt time.Time, exitCode *int, reason EndReason, stderrTail string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE sessions SET ended_at = ?, exit_code = ?, end_reason = ?, stderr_tail = ?
		WHERE id = ?`,
		endedAt.UnixMilli(), exitCode, reason, nullString(stderrTail), id)
	return err
}

// OpenSessions returns launches that never ended: after a hard quit, apps
// Cubby may have left running.
func (s *Store) OpenSessions(ctx context.Context) ([]Session, error) {
	return s.sessions(ctx, `WHERE ended_at IS NULL ORDER BY id`)
}

// LastSessions returns each app's most recent launch, by app ID.
func (s *Store) LastSessions(ctx context.Context) (map[string]Session, error) {
	all, err := s.sessions(ctx, `
		WHERE id IN (SELECT MAX(id) FROM sessions GROUP BY app_id)`)
	if err != nil {
		return nil, err
	}
	last := make(map[string]Session, len(all))
	for _, sess := range all {
		last[sess.AppID] = sess
	}
	return last, nil
}

// PlayTimes returns each app's total running time, by app ID. Launches still
// running count up to now.
func (s *Store) PlayTimes(ctx context.Context, now time.Time) (map[string]time.Duration, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT app_id, SUM(MAX(COALESCE(ended_at, ?) - started_at, 0)) FROM sessions GROUP BY app_id`,
		now.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // closing a read-only result set can't lose data

	times := make(map[string]time.Duration)
	for rows.Next() {
		var app string
		var ms int64
		if err := rows.Scan(&app, &ms); err != nil {
			return nil, err
		}
		times[app] = time.Duration(ms) * time.Millisecond
	}
	return times, rows.Err()
}

func (s *Store) sessions(ctx context.Context, where string) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, app_id, version_id, pid, port, started_at, process_started_at, log_path,
			ended_at, exit_code, end_reason, stderr_tail
		FROM sessions `+where)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // closing a read-only result set can't lose data

	var out []Session
	for rows.Next() {
		var sess Session
		var version, pid, port, processStarted, endedAt, exitCode sql.NullInt64
		var logPath, reason, tail sql.NullString
		var startedAt int64
		if err := rows.Scan(&sess.ID, &sess.AppID, &version, &pid, &port, &startedAt, &processStarted,
			&logPath, &endedAt, &exitCode, &reason, &tail); err != nil {
			return nil, err
		}
		sess.VersionID = version.Int64
		sess.PID, sess.Port = int(pid.Int64), int(port.Int64)
		sess.StartedAt = time.UnixMilli(startedAt)
		if processStarted.Valid {
			sess.ProcessStartedAt = time.UnixMicro(processStarted.Int64)
		}
		if endedAt.Valid {
			sess.EndedAt = time.UnixMilli(endedAt.Int64)
		}
		if exitCode.Valid {
			code := int(exitCode.Int64)
			sess.ExitCode = &code
		}
		sess.LogPath, sess.EndReason, sess.StderrTail = logPath.String, EndReason(reason.String), tail.String
		out = append(out, sess)
	}
	return out, rows.Err()
}

func nullInt(n int) sql.NullInt64 {
	return sql.NullInt64{Int64: int64(n), Valid: n != 0}
}

func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

func nullTime(t time.Time) sql.NullInt64 {
	return sql.NullInt64{Int64: t.UnixMicro(), Valid: !t.IsZero()}
}
