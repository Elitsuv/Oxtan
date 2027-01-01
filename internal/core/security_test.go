package core

import (
	"strings"
	"testing"
)

func TestValidateIdentifierRejectsMalformedCorpus(t *testing.T) {
	valid := []string{"users", "order_items", "user_123", "UserTable", "COL1", "A"}
	for _, id := range valid {
		got, err := ValidateIdentifier(id)
		if err != nil || got != id {
			t.Errorf("ValidateIdentifier(%q) = (%q, %v), want (%q, nil)", id, got, err, id)
		}
		quoted, err := QuoteIdentifier(id)
		if err != nil || quoted != "`"+id+"`" {
			t.Errorf("QuoteIdentifier(%q) = (%q, %v), want %q", id, quoted, err, "`"+id+"`")
		}
	}

	malformed := []string{
		"", " ", "   ", "users ", " users", "user name",
		"users; DROP TABLE users; --", "users; SELECT 1;",
		"users--", "users/*comment*/", "users#comment",
		"`users`", "`", "'", `"`,
		"users' OR '1'='1", `users" OR "1"="1`, `users\`,
		"user-table", "user.table", "user$table", "user@table",
		"user!table", "user%table", "user^table", "user&table",
		"user*table", "user(table)", "user+table", "user=table",
		"user<table", "user>table", "user?table", "user/table",
		"user|table", "user~table", "user`name",
		strings.Repeat("a", 65), strings.Repeat("a", 100),
		"tablé", "таблица", "用户",
		"users\x00", "users\n", "users\r", "users\t",
		"admin'--", "123;SELECT",
	}
	for _, id := range malformed {
		if _, err := ValidateIdentifier(id); err == nil {
			t.Errorf("ValidateIdentifier(%q) succeeded, want error", id)
		}
	}
}

func TestValidateReadOnlySQLFullCorpus(t *testing.T) {
	allowed := []string{
		"SELECT * FROM users",
		"SELECT 1;",
		"SELECT 'a;b' AS txt;",
		"SHOW TABLES",
		"DESCRIBE users",
		"DESC users",
		"EXPLAIN SELECT * FROM users",
		"WITH cte AS (SELECT 1 AS n) SELECT * FROM cte",
		"SELECT 'into outfile' AS msg",
		"SELECT 'it''s into outfile' AS msg",
		"SELECT `into outfile` FROM notes",
		"SELECT 'DELETE FROM users; DROP TABLE x' AS msg",
		"SELECT /* don't trip */ * FROM users",
	}
	for _, sql := range allowed {
		if err := ValidateReadOnlySQL(sql); err != nil {
			t.Errorf("ValidateReadOnlySQL(%q) returned unexpected error: %v", sql, err)
		}
	}

	blocked := []string{
		"",
		"   ",
		"SELECT * FROM users INTO OUTFILE '/tmp/out.csv'",
		"SELECT * FROM users INTO DUMPFILE '/tmp/out.bin'",
		"LOAD DATA INFILE '/etc/passwd' INTO TABLE users",
		"LOAD XML INFILE '/etc/passwd' INTO TABLE users",
		"SELECT * FROM users INTO /*bypass*/ OUTFILE '/tmp/out.csv'",
		"LOAD /*bypass*/ DATA INFILE '/etc/passwd' INTO TABLE users",
		"SELECT * FROM users INTO -- comment\nOUTFILE '/tmp/out.csv'",
		"SET SESSION TRANSACTION READ WRITE",
		"START TRANSACTION READ WRITE",
		"START TRANSACTION READ WRITE; DELETE FROM users; COMMIT",
		"BEGIN",
		"COMMIT",
		"ROLLBACK",
		"XA START 'tx1'",
		"/*c*/ SET GLOBAL max_connections = 1",
		"LOCK TABLES users WRITE",
		"UNLOCK TABLES",
		"CALL mutate_users()",
		"SELECT 1 /*! INTO OUTFILE '/tmp/x' */",
		"/*!50000 SET SESSION TRANSACTION READ WRITE */",
		"SELECT 1 /*!50000 ; DELETE FROM users */",
		"SELECT 1; SET GLOBAL max_connections = 1",
		"DO SLEEP(5)",
		"PREPARE stmt FROM 'DROP TABLE users'",
		"EXECUTE stmt",
		"FLUSH TABLES",
		"KILL 123",
		"SHUTDOWN",
		"SELECT 1; SELECT 2",
		"UPDATE users SET name='x'",
		"DELETE FROM users",
		"INSERT INTO users (name) VALUES ('x')",
		"ALTER TABLE users ADD COLUMN x INT",
		"DROP TABLE users",
		"CREATE TABLE t (id INT)",
		"TRUNCATE TABLE users",
		"GRANT ALL ON *.* TO 'x'@'%'",
		"REVOKE ALL ON *.* FROM 'x'@'%'",
		"SELECT 1 /* ' */; DELETE FROM users /* ' */",
		"SELECT 1 /* unclosed comment",
		"SELECT 'unclosed literal",
		"SELECT 1 /*!50000 unclosed",
		"SELECT 'a\\' ; DROP TABLE users",
	}
	for _, sql := range blocked {
		if err := ValidateReadOnlySQL(sql); err == nil {
			t.Errorf("ValidateReadOnlySQL(%q) succeeded, want error", sql)
		}
	}
}

func TestConvertPercentPlaceholders(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{
			in:   `SELECT * FROM users WHERE name = %s AND note = '%s literal' AND id = %s`,
			want: `SELECT * FROM users WHERE name = ? AND note = '%s literal' AND id = ?`,
		},
		{
			in:   `SELECT id FROM logs WHERE msg LIKE '%err%' AND level = %s`,
			want: `SELECT id FROM logs WHERE msg LIKE '%err%' AND level = ?`,
		},
		{
			in:   `SELECT * FROM t WHERE a = 'it\'s %s' AND b = %s`,
			want: `SELECT * FROM t WHERE a = 'it\'s %s' AND b = ?`,
		},
		{
			in:   `SELECT /* don't */ * FROM users WHERE id = %s`,
			want: `SELECT /* don't */ * FROM users WHERE id = ?`,
		},
		{
			in: `SELECT -- can't %s
* FROM users WHERE id = %s`,
			want: `SELECT -- can't %s
* FROM users WHERE id = ?`,
		},
	}
	for _, tc := range cases {
		if got := ConvertPercentPlaceholders(tc.in); got != tc.want {
			t.Errorf("ConvertPercentPlaceholders(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRedactSecret(t *testing.T) {
	if got := RedactSecret("auth failed: my_secret_123", "my_secret_123"); got != "auth failed: ***" {
		t.Errorf("unexpected redaction result: %q", got)
	}
	if got := RedactSecret("None of the hosts responded", ""); got != "None of the hosts responded" {
		t.Errorf("empty secret should not redact: %q", got)
	}
}
