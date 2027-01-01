package core

import (
	"fmt"
	"regexp"
	"strings"
)

const maxIdentifierLength = 64

var (
	identifierRE            = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)
	sqlStringLiteralRE      = regexp.MustCompile(`'(?:\\.|''|[^'])*'|"(?:\\.|""|[^"])*"|` + "`(?:``|[^`])*`")
	sqlConditionalCommentRE = regexp.MustCompile(`(?s)/\*!\d*\s*(.*?)\s*\*/`)
	sqlCommentRE            = regexp.MustCompile(`(?s)/\*.*?\*/|--[^\r\n]*|#[^\r\n]*`)
	readOnlyAllowedStmtRE   = regexp.MustCompile(`(?i)^\s*(?:SELECT|SHOW|DESCRIBE|DESC|EXPLAIN|WITH)\b`)
	readOnlyFileClauseRE    = regexp.MustCompile(`(?i)\bINTO\s+(?:OUTFILE|DUMPFILE)\b|\bLOAD\s+(?:DATA|XML)\b`)
	readOnlyBlockedStmtRE   = regexp.MustCompile(`(?i)(?:^|;)\s*(?:SET|START\s+TRANSACTION|BEGIN|COMMIT|ROLLBACK|XA|LOCK\s+TABLES|UNLOCK\s+TABLES|CALL|DO|HANDLER|PREPARE|EXECUTE|DEALLOCATE|FLUSH|KILL|SHUTDOWN|RESET|PURGE|INSTALL|UNINSTALL|IMPORT|GRANT|REVOKE)\b`)
)

// ValidateIdentifier ensures a SQL identifier contains only ASCII letters, digits,
// and underscores and is at most 64 characters long.
func ValidateIdentifier(name string) (string, error) {
	if name == "" {
		return "", NewSecurityError(
			"Identifier cannot be empty.",
			"Provide a valid table or column name.",
		)
	}
	if len(name) > maxIdentifierLength {
		preview := name
		if len(preview) > 15 {
			preview = preview[:15]
		}
		return "", NewSecurityError(
			fmt.Sprintf("Identifier '%s...' exceeds maximum length of %d characters.", preview, maxIdentifierLength),
			fmt.Sprintf("Shorten identifier to under %d characters.", maxIdentifierLength),
		)
	}
	if !identifierRE.MatchString(name) {
		return "", NewSecurityError(
			fmt.Sprintf("Invalid identifier '%s'. Identifiers must contain only letters, digits, and underscores.", name),
			"Remove special characters, spaces, dashes, or punctuation.",
		)
	}
	return name, nil
}

// QuoteIdentifier validates and backtick-quotes a SQL identifier.
func QuoteIdentifier(name string) (string, error) {
	valid, err := ValidateIdentifier(name)
	if err != nil {
		return "", err
	}
	return "`" + valid + "`", nil
}

// ValidateReadOnlySQL enforces a single-statement read-only allowlist and blocks
// unsafe clauses such as INTO OUTFILE, LOAD DATA, and session-modifying statements.
func ValidateReadOnlySQL(sql string) error {
	stripped := sqlStringLiteralRE.ReplaceAllString(sql, " ")
	// Unwrap MySQL conditional comments (/*!50000 ... */) before stripping normal comments.
	stripped = sqlConditionalCommentRE.ReplaceAllString(stripped, " $1 ")
	stripped = sqlCommentRE.ReplaceAllString(stripped, " ")

	normalized := strings.TrimSpace(stripped)
	normalized = strings.TrimRight(normalized, ";")
	normalized = strings.TrimSpace(normalized)

	if strings.Contains(normalized, ";") {
		return NewQueryError(
			"Multiple SQL statements are blocked in read-only mode.",
			"Run one statement at a time, or use --write if intended.",
		)
	}
	if readOnlyFileClauseRE.MatchString(normalized) {
		return NewQueryError(
			"File export/import clauses (INTO OUTFILE/DUMPFILE, LOAD DATA) are blocked in read-only mode.",
			"Use --write to allow file operations.",
		)
	}
	if readOnlyBlockedStmtRE.MatchString(normalized) {
		return NewQueryError(
			"Session-modifying, transaction-control, or procedural statements (SET, START TRANSACTION, LOCK/UNLOCK TABLES, CALL) are blocked in read-only mode.",
			"Use --write to allow state-changing statements.",
		)
	}
	if normalized == "" || !readOnlyAllowedStmtRE.MatchString(normalized) {
		return NewQueryError(
			"Only SELECT, SHOW, DESCRIBE, EXPLAIN, and WITH queries are allowed in read-only mode.",
			"Use --write to allow state-changing statements.",
		)
	}
	return nil
}

// RedactSecret masks non-empty secrets so driver errors never leak passwords.
func RedactSecret(text, secret string) string {
	if secret == "" {
		return text
	}
	return strings.ReplaceAll(text, secret, "***")
}

// ConvertPercentPlaceholders converts Python-style %s bind placeholders to MySQL ?
// placeholders outside of quoted string literals and backticked identifiers.
func ConvertPercentPlaceholders(sql string) string {
	var b strings.Builder
	b.Grow(len(sql))
	var quote byte
	for i := 0; i < len(sql); i++ {
		ch := sql[i]
		if quote != 0 {
			b.WriteByte(ch)
			if ch == '\\' && quote != '`' && i+1 < len(sql) {
				i++
				b.WriteByte(sql[i])
			} else if ch == quote {
				if i+1 < len(sql) && sql[i+1] == quote {
					i++
					b.WriteByte(sql[i])
				} else {
					quote = 0
				}
			}
			continue
		}
		if ch == '\'' || ch == '"' || ch == '`' {
			quote = ch
			b.WriteByte(ch)
			continue
		}
		if ch == '%' && i+1 < len(sql) && sql[i+1] == 's' {
			b.WriteByte('?')
			i++
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}
