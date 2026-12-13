// Package testdb provisions a real Postgres for integration tests: the cluster roles from
// db/bootstrap.sql, a fresh database, and all goose migrations applied as app_migrate.
//
// By default it starts a postgres:17 container with testcontainers. Set
// APP_TEST_DATABASE_URL to a superuser URL (e.g. postgres://postgres:postgres@localhost:5432/postgres)
// to reuse an existing server instead; each run then gets its own throwaway database.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/blazeisclone/chamilion-platform/internal/platform/db"
	"github.com/blazeisclone/chamilion-platform/migrations"
)

type Env struct {
	RW    *db.DB        // app_rw: what the API uses. Subject to RLS.
	Super *pgxpool.Pool // superuser on the test database: for assertions only (bypasses RLS).
	RWURL string
	Close func()
}

// Start provisions the database. Call once per test package (from TestMain).
func Start(ctx context.Context) (*Env, error) {
	var (
		superURL  string
		terminate = func() {}
	)
	if u := os.Getenv("APP_TEST_DATABASE_URL"); u != "" {
		superURL = u
	} else {
		c, err := tcpostgres.Run(ctx, "postgres:17-alpine",
			tcpostgres.WithDatabase("postgres"),
			tcpostgres.WithUsername("postgres"),
			tcpostgres.WithPassword("postgres"),
			tcpostgres.BasicWaitStrategies(),
		)
		if err != nil {
			return nil, fmt.Errorf("start postgres container (is Docker running? or set APP_TEST_DATABASE_URL): %w", err)
		}
		terminate = func() { _ = c.Terminate(context.Background()) }
		if superURL, err = c.ConnectionString(ctx, "sslmode=disable"); err != nil {
			terminate()
			return nil, err
		}
	}

	env, err := provision(ctx, superURL)
	if err != nil {
		terminate()
		return nil, err
	}
	inner := env.Close
	env.Close = func() { inner(); terminate() }
	return env, nil
}

func provision(ctx context.Context, superURL string) (*Env, error) {
	super, err := pgxpool.New(ctx, superURL)
	if err != nil {
		return nil, err
	}
	defer super.Close()
	if err := bootstrapRoles(ctx, super); err != nil {
		return nil, err
	}
	dbName := "app_test_" + randHex(6)
	if _, err := super.Exec(ctx, "CREATE DATABASE "+dbName+" OWNER app_migrate"); err != nil {
		return nil, fmt.Errorf("create test database: %w", err)
	}

	migrateURL := withCreds(superURL, "app_migrate", "app_migrate", dbName)
	if err := migrate(ctx, migrateURL); err != nil {
		return nil, err
	}

	rwURL := withCreds(superURL, "app_rw", "app_rw", dbName)
	rw, err := db.Open(ctx, rwURL)
	if err != nil {
		return nil, err
	}
	superTest, err := pgxpool.New(ctx, withDB(superURL, dbName))
	if err != nil {
		rw.Close()
		return nil, err
	}
	return &Env{RW: rw, Super: superTest, RWURL: rwURL, Close: func() {
		rw.Close()
		superTest.Close()
		if p, err := pgxpool.New(context.Background(), superURL); err == nil {
			_, _ = p.Exec(context.Background(), "DROP DATABASE IF EXISTS "+dbName+" WITH (FORCE)")
			p.Close()
		}
	}}, nil
}

// Migrate applies all goose migrations using the given (owner) connection URL.
func migrate(ctx context.Context, url string) error {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return err
	}
	sqlDB := stdlib.OpenDB(*cfg.ConnConfig)
	defer func() { _ = sqlDB.Close() }()
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		return err
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

// bootstrapRoles runs db/bootstrap.sql minus CREATE DATABASE, tolerating roles that
// already exist (when reusing a server).
func bootstrapRoles(ctx context.Context, pool *pgxpool.Pool) error {
	path, err := findRepoFile("db/bootstrap.sql")
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	for _, stmt := range splitSQL(string(raw)) {
		if strings.HasPrefix(strings.ToUpper(stmt), "CREATE DATABASE") {
			continue
		}
		if _, err := pool.Exec(ctx, stmt); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "42710" { // duplicate_object
				continue
			}
			return fmt.Errorf("bootstrap %q: %w", stmt, err)
		}
	}
	return nil
}

func splitSQL(s string) []string {
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "--") {
			lines = append(lines, l)
		}
	}
	var out []string
	for _, st := range strings.Split(strings.Join(lines, "\n"), ";") {
		if st = strings.TrimSpace(st); st != "" {
			out = append(out, st)
		}
	}
	return out
}

func findRepoFile(rel string) (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		p := filepath.Join(dir, rel)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("%s not found above working directory", rel)
		}
		dir = parent
	}
}

func withCreds(raw, user, pass, dbName string) string {
	u, _ := url.Parse(raw)
	u.User = url.UserPassword(user, pass)
	u.Path = "/" + dbName
	return u.String()
}

func withDB(raw, dbName string) string {
	u, _ := url.Parse(raw)
	u.Path = "/" + dbName
	return u.String()
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
