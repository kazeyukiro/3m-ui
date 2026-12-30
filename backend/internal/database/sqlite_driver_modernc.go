//go:build sqlite_modernc

package database

import (
	"strings"

	_ "modernc.org/sqlite"
)

const SQLiteDriverName = "sqlite"

// sqliteDSN adds connection-level pragmas understood by modernc.org/sqlite.
// The mattn-style ?_busy_timeout= parameter is silently ignored by this
// driver, so every pragma must be passed as _pragma=name(value) and is then
// applied to each newly opened connection.
func sqliteDSN(path string) string {
	if path == "" || path == ":memory:" || strings.HasPrefix(path, "file::memory:") {
		return path
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + "_pragma=busy_timeout(8000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)&_txlock=immediate"
}
