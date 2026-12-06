// Package database opens the SQLite connection used by the Jellypick API and
// applies the ent schema to it.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	_ "modernc.org/sqlite"

	"github.com/imeghazi/jellypick/backend/ent"
	"github.com/imeghazi/jellypick/backend/internal/config"
)

// sqliteDriverName is the database/sql driver name registered by
// modernc.org/sqlite. It is not ent's "sqlite3" label, so the client is built
// from an explicit *sql.DB instead of using the generated ent.Open helper.
const sqliteDriverName = "sqlite"

// inMemoryMarker is the SQLite path that selects a private in-memory database.
const inMemoryMarker = ":memory:"

// Connection pool settings. SQLite serialises writers, so the pool is kept
// small and every statement waits on a busy timeout instead of failing with
// "database is locked". WAL lets readers run concurrently with the writer.
const (
	maxOpenConns    = 4
	maxIdleConns    = 4
	busyTimeoutMS   = 15000
	maxIdleTime     = 5 * time.Minute
	maxConnLifetime = 30 * time.Minute
)

// Open connects to the SQLite database described by cfg and returns a client
// ready to serve queries. When cfg.AutoMigrate is true the ent schema is
// applied before returning, so a fresh deployment starts with a usable database.
//
// The caller owns the returned client and must close it. The error is nil only
// when the connection is usable and, when requested, the schema is present.
func Open(ctx context.Context, cfg config.DatabaseConfig) (*ent.Client, error) {
	client, _, err := open(ctx, cfg)
	return client, err
}

// open performs the real work of Open and additionally returns the underlying
// connection pool, so callers that need raw SQL access can reach it.
func open(ctx context.Context, cfg config.DatabaseConfig) (*ent.Client, *sql.DB, error) {
	if cfg.Driver != config.DriverSQLite {
		return nil, nil, fmt.Errorf("unsupported database driver %q, only %q is available", cfg.Driver, config.DriverSQLite)
	}

	dsn, err := buildDSN(cfg.URL)
	if err != nil {
		return nil, nil, err
	}

	sqlDB, err := sql.Open(sqliteDriverName, dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("opening the sqlite database: %w", err)
	}
	configurePool(sqlDB, cfg.URL)

	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, nil, fmt.Errorf("connecting to the sqlite database: %w", err)
	}

	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.SQLite, sqlDB)))

	if cfg.AutoMigrate {
		if err := migrate(ctx, client); err != nil {
			_ = client.Close()
			return nil, nil, err
		}
	}

	return client, sqlDB, nil
}

// migrate applies the ent schema to the database and reports a message that
// distinguishes a genuine failure from a migration that simply changed nothing.
func migrate(ctx context.Context, client *ent.Client) error {
	if err := client.Schema.Create(ctx); err != nil {
		return fmt.Errorf("applying the database schema: %w", err)
	}
	return nil
}

// configurePool applies the connection pool limits suited to SQLite. An
// in-memory database is pinned to a single connection unless it is shared,
// because each private in-memory database lives in its own connection.
func configurePool(sqlDB *sql.DB, rawURL string) {
	sqlDB.SetMaxIdleConns(maxIdleConns)
	sqlDB.SetMaxOpenConns(maxOpenConns)
	sqlDB.SetConnMaxIdleTime(maxIdleTime)
	sqlDB.SetConnMaxLifetime(maxConnLifetime)

	if isPrivateMemory(rawURL) {
		// A private in-memory database disappears with its connection, so the
		// pool must not open a second one.
		sqlDB.SetMaxOpenConns(1)
		sqlDB.SetMaxIdleConns(1)
	}
}

// isPrivateMemory reports whether the configured URL selects a private,
// unshared in-memory database.
func isPrivateMemory(rawURL string) bool {
	path, err := stripFileScheme(rawURL)
	if err != nil {
		return false
	}
	return path == inMemoryMarker
}

// buildDSN turns a configured database URL into a SQLite data source name with
// the pragmas the application relies on. It also creates the directory that
// will hold the database file, so a first run does not fail with a missing path.
func buildDSN(rawURL string) (string, error) {
	path, err := stripFileScheme(rawURL)
	if err != nil {
		return "", err
	}

	if path == inMemoryMarker {
		// cache=shared lets every pooled connection reach the same database,
		// which is what tests and short-lived processes expect from ":memory:".
		return inMemoryDSN(), nil
	}

	if err := ensureParentDir(path); err != nil {
		return "", err
	}

	query := url.Values{}
	query.Add("_pragma", "foreign_keys(1)")
	query.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", busyTimeoutMS))
	query.Add("_pragma", "journal_mode(WAL)")
	query.Add("_pragma", "synchronous(NORMAL)")
	query.Add("_txlock", "immediate")
	query.Add("_time_format", "sqlite")

	return path + "?" + query.Encode(), nil
}

// inMemoryDSN returns the data source name for a shared in-memory database.
func inMemoryDSN() string {
	query := url.Values{}
	query.Set("cache", "shared")
	query.Add("_pragma", "foreign_keys(1)")
	query.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", busyTimeoutMS))
	query.Add("_txlock", "immediate")
	query.Add("_time_format", "sqlite")
	return "file:" + inMemoryMarker + "?" + query.Encode()
}

// stripFileScheme removes an optional "file:" prefix and returns the bare path.
// It rejects URLs that carry credentials or a host, which are never valid for
// SQLite and would otherwise be silently misinterpreted as a filename.
func stripFileScheme(rawURL string) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", errors.New("the database URL is empty")
	}

	trimmed = strings.TrimPrefix(trimmed, "file:")
	if trimmed == "" {
		return "", errors.New("the database URL is empty after removing the file: scheme")
	}

	if parsed, err := url.Parse(trimmed); err == nil && (parsed.Host != "" || parsed.User != nil) {
		return "", fmt.Errorf("the database URL %q must be a SQLite file path, not a network location", rawURL)
	}

	return trimmed, nil
}

// ensureParentDir creates the directory that contains the database file, along
// with any missing parent, so the first run can create the file itself.
func ensureParentDir(path string) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolving the database path %q: %w", path, err)
	}

	dir := filepath.Dir(absolute)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("creating the database directory %q: %w", dir, err)
	}
	return nil
}
