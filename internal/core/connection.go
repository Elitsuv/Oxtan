package core

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
)

var tlsRegisterMu sync.Mutex

// Row represents a single result row keyed by column name.
type Row map[string]any

// QueryOptions configures connection and read-only execution behavior.
type QueryOptions struct {
	ReadOnly    bool
	Timeout     time.Duration
	ReadTimeout time.Duration
	Params      []any
}

func buildTLSConfig(profile Profile) (string, error) {
	if profile.SSLDisabled != nil && *profile.SSLDisabled {
		return "false", nil
	}
	if profile.SSLCA == "" && profile.SSLVerifyCert == nil && profile.SSLVerifyIdentity == nil {
		return "preferred", nil
	}

	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
	}
	var caHash string
	if profile.SSLCA != "" {
		pemBytes, err := os.ReadFile(profile.SSLCA)
		if err != nil {
			return "", NewConnectionError(
				fmt.Sprintf("Failed to read SSL CA certificate '%s': %v", profile.SSLCA, err),
				"Verify the --ssl-ca path exists and is readable.",
			)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pemBytes) {
			return "", NewConnectionError(
				fmt.Sprintf("Invalid PEM certificate in '%s'.", profile.SSLCA),
				"Provide a valid PEM-encoded CA certificate.",
			)
		}
		tlsCfg.RootCAs = pool
		sum := sha256.Sum256(pemBytes)
		caHash = hex.EncodeToString(sum[:8])
	}

	verifyCert := profile.SSLVerifyCert != nil && *profile.SSLVerifyCert
	verifyIdentity := profile.SSLVerifyIdentity != nil && *profile.SSLVerifyIdentity
	if verifyIdentity {
		tlsCfg.InsecureSkipVerify = false
		tlsCfg.ServerName = profile.Host
	} else if profile.SSLVerifyCert != nil && !verifyCert && profile.SSLCA == "" {
		tlsCfg.InsecureSkipVerify = true
	} else {
		tlsCfg.InsecureSkipVerify = false
	}

	cfgKey := fmt.Sprintf("oxtan_%s_%s_%t_%t", profile.Host, caHash, verifyCert, verifyIdentity)
	keySum := sha256.Sum256([]byte(cfgKey))
	cfgName := "oxtan_" + hex.EncodeToString(keySum[:8])

	tlsRegisterMu.Lock()
	defer tlsRegisterMu.Unlock()
	if err := mysql.RegisterTLSConfig(cfgName, tlsCfg); err != nil {
		return "", NewConnectionError(fmt.Sprintf("Failed to configure TLS: %v", err), "")
	}
	return cfgName, nil
}

func mapMySQLError(err error, profile Profile) *OxtanError {
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) {
		switch mysqlErr.Number {
		case 1045:
			return NewConnectionError(
				fmt.Sprintf("Access denied for user '%s' at host '%s'.", profile.User, profile.Host),
				"Verify username and password using 'oxtan add-db'.",
			)
		case 1049:
			return NewConnectionError(
				fmt.Sprintf("Database '%s' does not exist on server.", profile.Database),
				"Verify database name or create it in MySQL.",
			)
		case 2002, 2003:
			return NewConnectionError(
				fmt.Sprintf("Cannot connect to MySQL server at '%s:%d'.", profile.Host, profile.Port),
				"Ensure MySQL is running and network/firewall allows access.",
			)
		case 2006, 2013:
			return NewConnectionError(
				"MySQL connection was lost or timed out.",
				"Check server health and network stability.",
			)
		}
	}

	var netErr net.Error
	if errors.As(err, &netErr) {
		return NewConnectionError(
			fmt.Sprintf("Cannot connect to MySQL server at '%s:%d'.", profile.Host, profile.Port),
			"Ensure MySQL is running and network/firewall allows access.",
		)
	}

	msg := RedactSecret(err.Error(), profile.Password)
	return NewConnectionError(
		fmt.Sprintf("Database connection error: %s", msg),
		"Check server status and connection credentials.",
	)
}

func openDB(profile Profile, timeout, readTimeout time.Duration) (*sql.DB, error) {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	if readTimeout <= 0 {
		readTimeout = 30 * time.Second
	}

	tlsName, err := buildTLSConfig(profile)
	if err != nil {
		return nil, err
	}

	cfg := mysql.NewConfig()
	cfg.User = profile.User
	cfg.Passwd = profile.Password
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(profile.Host, strconv.Itoa(profile.Port))
	cfg.DBName = profile.Database
	cfg.Timeout = timeout
	cfg.ReadTimeout = readTimeout
	cfg.MultiStatements = false
	cfg.AllowAllFiles = false
	cfg.TLSConfig = tlsName
	cfg.ParseTime = false

	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, mapMySQLError(err, profile)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	return db, nil
}

func normalizeValue(raw any) any {
	switch v := raw.(type) {
	case nil:
		return nil
	case []byte:
		out := make([]byte, len(v))
		copy(out, v)
		return out
	default:
		return v
	}
}

func scanRowValues(rows *sql.Rows, cols []string) (Row, error) {
	raw := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return nil, err
	}
	colTypes, _ := rows.ColumnTypes()
	r := make(Row, len(cols))
	for i, name := range cols {
		val := normalizeValue(raw[i])
		if b, ok := val.([]byte); ok && i < len(colTypes) {
			dbType := strings.ToUpper(colTypes[i].DatabaseTypeName())
			if !strings.Contains(dbType, "BLOB") && !strings.Contains(dbType, "BINARY") {
				val = string(b)
			}
		}
		r[name] = val
	}
	return r, nil
}

// StreamQuery executes SQL and invokes onCols once, then onRow for each result row.
// When opts.ReadOnly is true, it validates the SQL allowlist and runs inside
// SET SESSION TRANSACTION READ ONLY.
func StreamQuery(
	ctx context.Context,
	profile Profile,
	querySQL string,
	opts QueryOptions,
	onCols func(cols []string) error,
	onRow func(row Row) error,
) error {
	if opts.ReadOnly {
		if err := ValidateReadOnlySQL(querySQL); err != nil {
			return err
		}
	}

	db, err := openDB(profile, opts.Timeout, opts.ReadTimeout)
	if err != nil {
		return err
	}
	defer db.Close()

	conn, err := db.Conn(ctx)
	if err != nil {
		return mapMySQLError(err, profile)
	}
	defer conn.Close()

	if opts.ReadOnly {
		if _, err := conn.ExecContext(ctx, "SET SESSION TRANSACTION READ ONLY"); err != nil {
			return mapMySQLError(err, profile)
		}
	}

	execSQL := ConvertPercentPlaceholders(querySQL)

	var tx *sql.Tx
	if !opts.ReadOnly {
		if strings.TrimSpace(querySQL) == "" {
			return NewQueryError("Query cannot be empty.", "Pass a SQL statement to execute.")
		}
		tx, err = conn.BeginTx(ctx, nil)
		if err != nil {
			return mapMySQLError(err, profile)
		}
		strippedForKind, _ := sanitizeSQLForInspection(querySQL)
		if !readOnlyAllowedStmtRE.MatchString(strings.TrimSpace(strippedForKind)) {
			res, err := tx.ExecContext(ctx, execSQL, opts.Params...)
			if err != nil {
				_ = tx.Rollback()
				return mapQueryError(err, profile)
			}
			if err := tx.Commit(); err != nil {
				return mapQueryError(err, profile)
			}
			affected, _ := res.RowsAffected()
			if err := onCols([]string{"affected_rows"}); err != nil {
				return err
			}
			return onRow(Row{"affected_rows": affected})
		}
	}

	var rows *sql.Rows
	if tx != nil {
		rows, err = tx.QueryContext(ctx, execSQL, opts.Params...)
	} else {
		rows, err = conn.QueryContext(ctx, execSQL, opts.Params...)
	}
	if err != nil {
		if tx != nil {
			_ = tx.Rollback()
		}
		return mapQueryError(err, profile)
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		if tx != nil {
			_ = tx.Rollback()
		}
		return mapQueryError(err, profile)
	}

	if err := onCols(cols); err != nil {
		if tx != nil {
			_ = tx.Rollback()
		}
		return err
	}
	for rows.Next() {
		r, err := scanRowValues(rows, cols)
		if err != nil {
			if tx != nil {
				_ = tx.Rollback()
			}
			return mapQueryError(err, profile)
		}
		if err := onRow(r); err != nil {
			if tx != nil {
				_ = tx.Rollback()
			}
			return err
		}
	}
	if err := rows.Err(); err != nil {
		if tx != nil {
			_ = tx.Rollback()
		}
		return mapQueryError(err, profile)
	}
	if tx != nil {
		if err := tx.Commit(); err != nil {
			return mapQueryError(err, profile)
		}
	}
	return nil
}

func mapQueryError(err error, profile Profile) *OxtanError {
	msg := RedactSecret(err.Error(), profile.Password)
	lower := strings.ToLower(msg)
	var mysqlErr *mysql.MySQLError
	if strings.Contains(lower, "read-only") || strings.Contains(lower, "read only") || (errors.As(err, &mysqlErr) && mysqlErr.Number == 1792) {
		return NewQueryError(
			"Cannot execute modifying query in read-only mode.",
			"Use --write to allow database modifications.",
		)
	}
	return NewQueryError(
		fmt.Sprintf("Query execution failed: %s", msg),
		"Verify SQL syntax and database permissions.",
	)
}

// ExecuteQuery executes a query and collects all rows in memory.
func ExecuteQuery(ctx context.Context, profile Profile, querySQL string, opts QueryOptions) ([]string, []Row, error) {
	var cols []string
	var rows []Row
	err := StreamQuery(ctx, profile, querySQL, opts, func(c []string) error {
		cols = c
		return nil
	}, func(r Row) error {
		rows = append(rows, r)
		return nil
	})
	return cols, rows, err
}

// TestConnection connects, queries SELECT VERSION(), and returns server version + latency.
func TestConnection(ctx context.Context, profile Profile) (string, float64, error) {
	start := time.Now()
	_, rows, err := ExecuteQuery(ctx, profile, "SELECT VERSION() AS version", QueryOptions{
		ReadOnly: true,
		Timeout:  5 * time.Second,
	})
	if err != nil {
		return "", 0, err
	}
	version := "unknown"
	if len(rows) > 0 && rows[0]["version"] != nil {
		version = fmt.Sprint(rows[0]["version"])
	}
	latencyMs := float64(time.Since(start).Microseconds()) / 1000.0
	return version, latencyMs, nil
}
