package database

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/imeghazi/jellypick/backend/internal/config"
)

// openTestDB opens a database in a temporary directory and returns the client
// together with a cleanup function that removes the directory.
func openTestDB(t *testing.T) (*sql.DB, string) {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "jellypick.db")

	client, raw, err := open(context.Background(), config.DatabaseConfig{
		Driver:      config.DriverSQLite,
		URL:         "file:" + path,
		AutoMigrate: true,
	})
	if err != nil {
		t.Fatalf("open returned an unexpected error: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	return raw, path
}

// TestOpenCreatesSchemaAndDirectory checks that a first run creates the missing
// parent directory, applies the whole schema and leaves the file on disk.
func TestOpenCreatesSchemaAndDirectory(t *testing.T) {
	sqlDB, path := openTestDB(t)

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the database file was not created: %v", err)
	}

	tables := listTables(t, sqlDB)
	want := []string{
		"users",
		"local_credentials",
		"sessions",
		"guest_identities",
		"guest_devices",
		"guest_identity_devices",
		"parties",
		"party_participants",
		"proposals",
		"votes",
		"vetos",
	}
	for _, name := range want {
		if _, ok := tables[name]; !ok {
			t.Errorf("table %q is missing from the migrated schema", name)
		}
	}
}

// TestOpenEnablesForeignKeys checks that the foreign_keys pragma is applied,
// since SQLite ignores foreign keys by default and the schema depends on them.
func TestOpenEnablesForeignKeys(t *testing.T) {
	sqlDB, _ := openTestDB(t)

	var enabled int
	if err := sqlDB.QueryRow("PRAGMA foreign_keys").Scan(&enabled); err != nil {
		t.Fatalf("reading the foreign_keys pragma: %v", err)
	}
	if enabled != 1 {
		t.Errorf("foreign_keys = %d, want 1", enabled)
	}
}

// TestOpenEnablesWAL checks that write-ahead logging is on, which is what lets
// readers run while a write transaction is open.
func TestOpenEnablesWAL(t *testing.T) {
	sqlDB, _ := openTestDB(t)

	var mode string
	if err := sqlDB.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatalf("reading the journal_mode pragma: %v", err)
	}
	if !strings.EqualFold(mode, "wal") {
		t.Errorf("journal_mode = %q, want wal", mode)
	}
}

// TestOpenRejectsNetworkLocations checks that a URL pointing at a host is
// rejected instead of being silently used as a filename.
func TestOpenRejectsNetworkLocations(t *testing.T) {
	tests := []string{
		"postgres://user@db:5432/jellypick",
		"mysql://user@db/jellypick",
		"file://host/path.db",
	}

	for _, raw := range tests {
		t.Run(raw, func(t *testing.T) {
			_, err := Open(context.Background(), config.DatabaseConfig{
				Driver: config.DriverSQLite,
				URL:    raw,
			})
			if err == nil {
				t.Fatalf("Open accepted the network location %q", raw)
			}
		})
	}
}

// TestOpenRejectsUnsupportedDriver checks the guard that keeps a future driver
// from being passed to the SQLite code path.
func TestOpenRejectsUnsupportedDriver(t *testing.T) {
	_, err := Open(context.Background(), config.DatabaseConfig{
		Driver: "postgres",
		URL:    "file:./x.db",
	})
	if err == nil {
		t.Fatal("Open accepted an unsupported driver")
	}
	if !strings.Contains(err.Error(), "unsupported database driver") {
		t.Errorf("error = %q, want it to mention the unsupported driver", err.Error())
	}
}

// TestOpenInMemory checks that a shared in-memory database survives across
// pooled connections, which is what makes it usable from tests.
func TestOpenInMemory(t *testing.T) {
	client, raw, err := open(context.Background(), config.DatabaseConfig{
		Driver:      config.DriverSQLite,
		URL:         ":memory:",
		AutoMigrate: true,
	})
	if err != nil {
		t.Fatalf("open returned an unexpected error: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	tables := listTables(t, raw)
	if _, ok := tables["parties"]; !ok {
		t.Error("the in-memory database was not migrated")
	}
}

// TestBuildDSN covers the URL parsing rules in isolation. The pragma values are
// checked after decoding, because the data source name is URL encoded.
func TestBuildDSN(t *testing.T) {
	tests := []struct {
		name       string
		raw        string
		wantPath   string
		wantErrors bool
	}{
		{
			name:     "bare path",
			raw:      "./data/app.db",
			wantPath: "./data/app.db",
		},
		{
			name:     "file scheme",
			raw:      "file:./data/app.db",
			wantPath: "./data/app.db",
		},
		{
			name:     "memory database",
			raw:      ":memory:",
			wantPath: "file::memory:",
		},
		{
			name:       "empty url",
			raw:        "   ",
			wantErrors: true,
		},
		{
			name:       "file scheme only",
			raw:        "file:",
			wantErrors: true,
		},
		{
			name:       "network location",
			raw:        "postgres://user@db:5432/jellypick",
			wantErrors: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dsn, err := buildDSN(tt.raw)
			if tt.wantErrors {
				if err == nil {
					t.Fatalf("buildDSN accepted %q and returned %q", tt.raw, dsn)
				}
				return
			}
			if err != nil {
				t.Fatalf("buildDSN returned an unexpected error: %v", err)
			}

			path, query := splitDSN(t, dsn)
			if path != tt.wantPath {
				t.Errorf("path = %q, want %q", path, tt.wantPath)
			}
			assertPragmas(t, path, query)
		})
	}
}

// splitDSN separates the data source name into its path and query parts,
// failing the test when the data source name is malformed.
func splitDSN(t *testing.T, dsn string) (string, url.Values) {
	t.Helper()

	pos := strings.Index(dsn, "?")
	if pos < 0 {
		t.Fatalf("dsn %q has no query string", dsn)
	}

	query, err := url.ParseQuery(dsn[pos+1:])
	if err != nil {
		t.Fatalf("parsing the dsn query of %q: %v", dsn, err)
	}
	return dsn[:pos], query
}

// assertPragmas checks that the data source name carries every pragma the
// application depends on. Journal mode pragmas are file only, so they are
// skipped for the in-memory database.
func assertPragmas(t *testing.T, path string, query url.Values) {
	t.Helper()

	pragmas := strings.Join(query["_pragma"], "|")
	want := []string{"foreign_keys(1)", "busy_timeout("}
	if !strings.HasPrefix(path, "file::memory:") {
		want = append(want, "journal_mode(WAL)", "synchronous(NORMAL)")
	}
	for _, fragment := range want {
		if !strings.Contains(pragmas, fragment) {
			t.Errorf("pragmas %q do not contain %q", pragmas, fragment)
		}
	}
	if got := query.Get("_txlock"); got != "immediate" {
		t.Errorf("_txlock = %q, want immediate", got)
	}
	// The driver defaults to time.Time.String, which appends the monotonic clock
	// reading. That suffix is process-local, so it must not reach the file.
	if got := query.Get("_time_format"); got != "sqlite" {
		t.Errorf("_time_format = %q, want sqlite", got)
	}
}

// listTables returns the set of table names currently defined in the database.
func listTables(t *testing.T, sqlDB *sql.DB) map[string]bool {
	t.Helper()

	rows, err := sqlDB.Query("SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		t.Fatalf("listing tables: %v", err)
	}
	defer rows.Close()

	tables := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scanning a table name: %v", err)
		}
		tables[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterating tables: %v", err)
	}
	return tables
}

// TestTimestampsRoundTripWithoutMonotonicClock checks that a time value written
// through ent survives a read intact and that the stored text carries no
// process-local monotonic reading.
//
// The driver falls back to time.Time.String when no write format is configured,
// and String appends the monotonic clock reading ("m=+2592000..."). That suffix
// is meaningless outside the process that produced it: it defeats lexicographic
// ordering once the reading resets, and no other tool can parse the column back.
// The data source name therefore pins an explicit format.
func TestTimestampsRoundTripWithoutMonotonicClock(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	client, raw, err := open(ctx, config.DatabaseConfig{
		Driver:      config.DriverSQLite,
		URL:         "file:" + filepath.Join(dir, "jellypick.db"),
		AutoMigrate: true,
	})
	if err != nil {
		t.Fatalf("open returned an unexpected error: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	created := time.Now()
	expires := created.Add(30 * 24 * time.Hour)

	if _, err := client.Session.Create().
		SetTokenHash("token-hash").
		SetExpiresAt(expires).
		SetCreatedAt(created).
		SetLastSeenAt(created).
		Save(ctx); err != nil {
		t.Fatalf("creating the session: %v", err)
	}

	var stored string
	if err := raw.QueryRow(`SELECT created_at FROM sessions LIMIT 1`).Scan(&stored); err != nil {
		t.Fatalf("reading the raw timestamp: %v", err)
	}
	if strings.Contains(stored, "m=") {
		t.Errorf("the stored timestamp %q carries a monotonic reading", stored)
	}

	var readBack time.Time
	if err := raw.QueryRow(`SELECT created_at FROM sessions LIMIT 1`).Scan(&readBack); err != nil {
		t.Fatalf("scanning the timestamp: %v", err)
	}
	if !readBack.Equal(created) {
		t.Errorf("created_at round-tripped to %s, want %s", readBack, created)
	}

	var expiresBack time.Time
	if err := raw.QueryRow(`SELECT expires_at FROM sessions LIMIT 1`).Scan(&expiresBack); err != nil {
		t.Fatalf("scanning the expiry: %v", err)
	}
	if !expiresBack.Equal(expires) {
		t.Errorf("expires_at round-tripped to %s, want %s", expiresBack, expires)
	}
}

// TestTimestampsSortLexicographically checks that the stored text orders the same
// way the instants do, which is what the expiry queries rely on. A monotonic
// reading in the column would break this as soon as the process restarts.
func TestTimestampsSortLexicographically(t *testing.T) {
	sqlDB, _ := openTestDB(t)

	earlier := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	later := time.Date(2026, 1, 2, 3, 4, 6, 0, time.UTC)

	for index, stamp := range []time.Time{later, earlier} {
		if _, err := sqlDB.Exec(
			`INSERT INTO sessions (token_hash, expires_at, created_at, last_seen_at) VALUES (?, ?, ?, ?)`,
			fmt.Sprintf("hash-%d", index), stamp, stamp, stamp); err != nil {
			t.Fatalf("inserting a session: %v", err)
		}
	}

	var ordered []string
	rows, err := sqlDB.Query(`SELECT created_at FROM sessions ORDER BY created_at`)
	if err != nil {
		t.Fatalf("selecting the timestamps: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			t.Fatalf("scanning a timestamp: %v", err)
		}
		ordered = append(ordered, value)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterating the timestamps: %v", err)
	}

	if len(ordered) != 2 {
		t.Fatalf("got %d rows, want 2", len(ordered))
	}
	if ordered[0] >= ordered[1] {
		t.Errorf("the stored timestamps are out of order: %q then %q", ordered[0], ordered[1])
	}

	var first time.Time
	if err := sqlDB.QueryRow(
		`SELECT created_at FROM sessions ORDER BY created_at LIMIT 1`).Scan(&first); err != nil {
		t.Fatalf("scanning the earliest timestamp: %v", err)
	}
	if !first.Equal(earlier) {
		t.Errorf("the earliest stored timestamp is %s, want %s", first, earlier)
	}
}
