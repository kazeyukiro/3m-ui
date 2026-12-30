//go:build !sqlite_modernc

package database

import "strings"

const SQLiteDriverName = "sqlite3"

// sqliteDSN adds connection-level pragmas understood by mattn/go-sqlite3.
// WAL keeps backups/VACUUM from colliding with live writes; busy_timeout and
// synchronous=NORMAL smooth short write bursts.
func sqliteDSN(path string) string {
	if path == "" || path == ":memory:" || strings.HasPrefix(path, "file::memory:") {
		return path
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + "_busy_timeout=8000&_journal_mode=WAL&_synchronous=NORMAL&_foreign_keys=on"
}
