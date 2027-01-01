package core

import (
	"fmt"
	"regexp"
	"strings"
)

const maxIdentifierLength = 64

var (
	identifierRE          = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)
	readOnlyAllowedStmtRE = regexp.MustCompile(`(?i)^\s*(?:SELECT|SHOW|DESCRIBE|DESC|EXPLAIN|WITH)\b`)
	readOnlyFileClauseRE  = regexp.MustCompile(`(?i)\bINTO\s+(?:OUTFILE|DUMPFILE)\b|\bLOAD\s+(?:DATA|XML)\b`)
	readOnlyBlockedStmtRE = regexp.MustCompile(`(?i)(?:^|;)\s*(?:SET|START\s+TRANSACTION|BEGIN|COMMIT|ROLLBACK|XA|LOCK\s+TABLES|UNLOCK\s+TABLES|CALL|DO|HANDLER|PREPARE|EXECUTE|DEALLOCATE|FLUSH|KILL|SHUTDOWN|RESET|PURGE|INSTALL|UNINSTALL|IMPORT|GRANT|REVOKE)\b`)
)

func ValidateIdentifier(name string) (string, error) {
	if name == "" {
		return "", NewSecurityError(
			"Identifier cannot be empty.",
			"Provide a valid table or column name.",
		)
	}
	if len(name) > maxIdentifierLength {
		return "", NewSecurityError(
			fmt.Sprintf("Identifier '%s...' exceeds maximum length of %d characters.", name[:15], maxIdentifierLength),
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

func QuoteIdentifier(name string) (string, error) {
	valid, err := ValidateIdentifier(name)
	if err != nil {
		return "", err
	}
	return "`" + valid + "`", nil
}

// sanitizeSQLForInspection strips string/identifier literals and normal comments
// in a single pass so interleaved tokens like /* ' */; DELETE /* ' */ cannot
// trick the read-only guard. MySQL conditional comments (/*!...*/) are unwrapped
// so their inner SQL is still inspected. Returns an error on unclosed literals
// or block comments (fail-closed).
func sanitizeSQLForInspection(sql string) (string, error) {
	var b strings.Builder
	b.Grow(len(sql))

	n := len(sql)
	for i := 0; i < n; {
		ch := sql[i]

		// Block comment or MySQL conditional comment.
		if ch == '/' && i+1 < n && sql[i+1] == '*' {
			if i+2 < n && sql[i+2] == '!' {
				// Unwrap /*!NNNNN ... */ by emitting its inner text directly.
				j := i + 3
				for j < n && sql[j] >= '0' && sql[j] <= '9' {
					j++
				}
				end := strings.Index(sql[j:], "*/")
				if end < 0 {
					return "", NewQueryError(
						"Unclosed MySQL conditional comment blocked in read-only mode.",
						"Close the comment or use --write if intended.",
					)
				}
				b.WriteByte(' ')
				b.WriteString(sql[j : j+end])
				b.WriteByte(' ')
				i = j + end + 2
				continue
			}
			end := strings.Index(sql[i+2:], "*/")
			if end < 0 {
				return "", NewQueryError(
					"Unclosed block comment blocked in read-only mode.",
					"Close the comment or use --write if intended.",
				)
			}
			b.WriteByte(' ')
			i = i + 2 + end + 2
			continue
		}

		// Line comment: -- or #.
		if ch == '#' || (ch == '-' && i+1 < n && sql[i+1] == '-') {
			for i < n && sql[i] != '\n' && sql[i] != '\r' {
				i++
			}
			b.WriteByte(' ')
			continue
		}

		// Quoted string or backticked identifier.
		if ch == '\'' || ch == '"' || ch == '`' {
			quote := ch
			i++
			closed := false
			for i < n {
				c := sql[i]
				if c == '\\' && quote != '`' && i+1 < n {
					i += 2
					continue
				}
				if c == quote {
					if i+1 < n && sql[i+1] == quote {
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return "", NewQueryError(
					"Unclosed quoted literal blocked in read-only mode.",
					"Check SQL quoting or use --write if intended.",
				)
			}
			b.WriteByte(' ')
			continue
		}

		b.WriteByte(ch)
		i++
	}
	return b.String(), nil
}

// ValidateReadOnlySQL enforces a single-statement read-only allowlist.
func ValidateReadOnlySQL(sql string) error {
	stripped, err := sanitizeSQLForInspection(sql)
	if err != nil {
		return err
	}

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

func RedactSecret(text, secret string) string {
	if secret == "" {
		return text
	}
	return strings.ReplaceAll(text, secret, "***")
}

// ConvertPercentPlaceholders rewrites Python-style %s placeholders to ? outside
// quoted literals and comments.
func ConvertPercentPlaceholders(sql string) string {
	var b strings.Builder
	b.Grow(len(sql))
	n := len(sql)
	for i := 0; i < n; {
		ch := sql[i]

		if ch == '/' && i+1 < n && sql[i+1] == '*' {
			end := strings.Index(sql[i+2:], "*/")
			if end < 0 {
				b.WriteString(sql[i:])
				break
			}
			b.WriteString(sql[i : i+2+end+2])
			i = i + 2 + end + 2
			continue
		}
		if ch == '#' || (ch == '-' && i+1 < n && sql[i+1] == '-') {
			start := i
			for i < n && sql[i] != '\n' && sql[i] != '\r' {
				i++
			}
			b.WriteString(sql[start:i])
			continue
		}
		if ch == '\'' || ch == '"' || ch == '`' {
			quote := ch
			b.WriteByte(ch)
			i++
			for i < n {
				c := sql[i]
				b.WriteByte(c)
				if c == '\\' && quote != '`' && i+1 < n {
					i++
					b.WriteByte(sql[i])
					i++
					continue
				}
				if c == quote {
					if i+1 < n && sql[i+1] == quote {
						i++
						b.WriteByte(sql[i])
						i++
						continue
					}
					i++
					break
				}
				i++
			}
			continue
		}
		if ch == '%' && i+1 < n && sql[i+1] == 's' {
			b.WriteByte('?')
			i += 2
			continue
		}
		b.WriteByte(ch)
		i++
	}
	return b.String()
}
