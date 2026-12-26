"""MySQL connection management and execution for Oxtan.

Implements context-managed database connections, read-only session enforcement,
stale-connection error handling, and chunked cursor streaming.
"""

import re
import time
from contextlib import contextmanager
from typing import Any, Dict, Generator, Iterable, List, Optional, Sequence, Tuple

from oxtan.core.errors import DatabaseConnectionError, QueryExecutionError

_SQL_STRING_LITERAL_RE = re.compile(r"'(?:\\.|''|[^'])*'|\"(?:\\.|\"\"|[^\"])*\"|`(?:``|[^`])*`")
_SQL_CONDITIONAL_COMMENT_RE = re.compile(r"/\*!\d*\s*(.*?)\s*\*/", re.DOTALL)
_SQL_COMMENT_RE = re.compile(r"/\*.*?\*/|--[^\r\n]*|#[^\r\n]*", re.DOTALL)
_READ_ONLY_ALLOWED_STMT_RE = re.compile(
    r"^\s*(?:SELECT|SHOW|DESCRIBE|DESC|EXPLAIN|WITH)\b",
    re.IGNORECASE,
)
_READ_ONLY_FILE_CLAUSE_RE = re.compile(r"\bINTO\s+(?:OUTFILE|DUMPFILE)\b|\bLOAD\s+(?:DATA|XML)\b", re.IGNORECASE)
_READ_ONLY_BLOCKED_STMT_RE = re.compile(
    r"(?:^|;)\s*(?:SET|START\s+TRANSACTION|BEGIN|COMMIT|ROLLBACK|XA|LOCK\s+TABLES|UNLOCK\s+TABLES|"
    r"CALL|DO|HANDLER|PREPARE|EXECUTE|DEALLOCATE|FLUSH|"
    r"KILL|SHUTDOWN|RESET|PURGE|INSTALL|UNINSTALL|IMPORT|GRANT|REVOKE)\b",
    re.IGNORECASE,
)


def _validate_read_only_sql(sql: str) -> None:
    """Enforce single-statement read-only allowlist and block unsafe clauses."""
    stripped_sql = _SQL_STRING_LITERAL_RE.sub(" ", sql)
    # Unwrap MySQL conditional comments (/*!50000 ... */) before stripping normal comments.
    stripped_sql = _SQL_CONDITIONAL_COMMENT_RE.sub(r" \1 ", stripped_sql)
    stripped_sql = _SQL_COMMENT_RE.sub(" ", stripped_sql)
    normalized_sql = stripped_sql.strip().rstrip(";").strip()
    if ";" in normalized_sql:
        raise QueryExecutionError(
            "Multiple SQL statements are blocked in read-only mode.",
            fix_hint="Run one statement at a time, or use --write if intended.",
        )
    if _READ_ONLY_FILE_CLAUSE_RE.search(normalized_sql):
        raise QueryExecutionError(
            "File export/import clauses (INTO OUTFILE/DUMPFILE, LOAD DATA) are blocked in read-only mode.",
            fix_hint="Use --write to allow file operations.",
        )
    if _READ_ONLY_BLOCKED_STMT_RE.search(normalized_sql):
        raise QueryExecutionError(
            "Session-modifying, transaction-control, or procedural statements "
            "(SET, START TRANSACTION, LOCK/UNLOCK TABLES, CALL) are blocked in read-only mode.",
            fix_hint="Use --write to allow state-changing statements.",
        )
    if not normalized_sql or not _READ_ONLY_ALLOWED_STMT_RE.match(normalized_sql):
        raise QueryExecutionError(
            "Only SELECT, SHOW, DESCRIBE, EXPLAIN, and WITH queries are allowed in read-only mode.",
            fix_hint="Use --write to allow state-changing statements.",
        )


def _redact_secret(text: str, secret: str) -> str:
    """Mask non-empty secrets so driver exceptions never leak passwords."""
    if secret:
        return text.replace(secret, "***")
    return text


def _map_mysql_error(error: Exception, profile: Dict[str, Any]) -> DatabaseConnectionError:
    """Map driver errors to user-friendly DatabaseConnectionError with safe hints."""
    errno = getattr(error, "errno", None)
    err_msg = _redact_secret(str(error), str(profile.get("password") or ""))

    # 1045: Access denied
    if errno == 1045:
        user = profile.get("user", "")
        host = profile.get("host", "")
        return DatabaseConnectionError(
            f"Access denied for user '{user}' at host '{host}'.",
            fix_hint="Verify username and password using 'oxtan add-db'.",
        )

    if errno in (2002, 2003):
        host = profile.get("host", "")
        port = profile.get("port", 3306)
        return DatabaseConnectionError(
            f"Cannot connect to MySQL server at '{host}:{port}'.",
            fix_hint="Ensure MySQL is running and network/firewall allows access.",
        )

    if errno == 1049:
        database = profile.get("database", "")
        return DatabaseConnectionError(
            f"Database '{database}' does not exist on server.",
            fix_hint="Verify database name or create it in MySQL.",
        )

    if errno in (2006, 2013):
        return DatabaseConnectionError(
            "MySQL connection was lost or timed out.",
            fix_hint="Check server health and network stability.",
        )

    return DatabaseConnectionError(
        f"Database connection error: {err_msg}",
        fix_hint="Check server status and connection credentials.",
    )


@contextmanager
def get_connection(
    profile: Dict[str, Any],
    read_only: bool = False,
    timeout: int = 10,
    read_timeout: int = 30,
) -> Generator[Any, None, None]:
    """Context manager yielding a live MySQL connection.

    Always closes the connection on exit.
    Enforces SET SESSION TRANSACTION READ ONLY if read_only=True.
    """
    # Lazy import of mysql.connector
    try:
        import mysql.connector
    except ImportError as e:
        raise DatabaseConnectionError(
            "MySQL driver (mysql-connector-python) is not installed.",
            fix_hint="Install dependencies with 'pip install .'.",
        ) from e

    connect_kwargs: Dict[str, Any] = {
        "host": profile["host"],
        "port": profile["port"],
        "user": profile["user"],
        "password": profile.get("password", ""),
        "database": profile.get("database"),
        "connection_timeout": timeout,
        "read_timeout": read_timeout,
        "allow_local_infile": False,
        "client_flags": [-mysql.connector.constants.ClientFlag.MULTI_STATEMENTS],
    }
    for ssl_key in ("ssl_ca", "ssl_verify_cert", "ssl_verify_identity", "ssl_disabled"):
        if ssl_key in profile and profile[ssl_key] is not None:
            connect_kwargs[ssl_key] = profile[ssl_key]

    conn = None
    try:
        conn = mysql.connector.connect(**connect_kwargs)
    except Exception as e:
        raise _map_mysql_error(e, profile) from e

    try:
        if read_only:
            cursor = conn.cursor()
            try:
                cursor.execute("SET SESSION TRANSACTION READ ONLY")
            finally:
                cursor.close()
        yield conn
    finally:
        if conn is not None:
            try:
                conn.close()
            except Exception:
                pass  # nosec B110


def collect_rows(chunks: Iterable[List[Dict[str, Any]]]) -> List[Dict[str, Any]]:
    """Flatten streamed query chunks into a list of row dicts."""
    rows: List[Dict[str, Any]] = []
    for chunk in chunks:
        rows.extend(chunk)
    return rows


@contextmanager
def stream_query(
    profile: Dict[str, Any],
    sql: str,
    params: Optional[Sequence[Any]] = None,
    read_only: bool = True,
    chunk_size: int = 1000,
    read_timeout: int = 30,
) -> Generator[Tuple[List[str], Generator[List[Dict[str, Any]], None, None]], None, None]:
    """Execute a query and stream result chunks while keeping the cursor alive."""
    if chunk_size < 1:
        raise QueryExecutionError(
            "Chunk size must be a positive integer.",
            fix_hint="Pass chunk_size >= 1.",
        )
    if read_only:
        _validate_read_only_sql(sql)

    with get_connection(profile, read_only=read_only, read_timeout=read_timeout) as conn:
        cursor = conn.cursor(dictionary=True)
        try:
            cursor.execute(sql, tuple(params) if params else None)

            if cursor.description is None:
                if not read_only:
                    conn.commit()
                rowcount = cursor.rowcount

                def _affected_rows_chunks() -> Generator[List[Dict[str, Any]], None, None]:
                    yield [{"affected_rows": rowcount}]

                yield ["affected_rows"], _affected_rows_chunks()
                return

            column_names = [col[0] for col in cursor.description]

            def _fetch_chunks() -> Generator[List[Dict[str, Any]], None, None]:
                while True:
                    rows = cursor.fetchmany(chunk_size)
                    if not rows:
                        break
                    yield rows

            yield column_names, _fetch_chunks()
        except Exception as e:
            if not read_only:
                try:
                    conn.rollback()
                except Exception:
                    pass  # nosec B110
            # Check if this is a read-only transaction violation
            err_msg = _redact_secret(str(e), str(profile.get("password") or ""))
            msg_lower = err_msg.lower()
            if "read-only" in msg_lower or "read only" in msg_lower or getattr(e, "errno", None) == 1792:
                raise QueryExecutionError(
                    "Cannot execute modifying query in read-only mode.",
                    fix_hint="Use --write to allow database modifications.",
                ) from e
            raise QueryExecutionError(
                f"Query execution failed: {err_msg}",
                fix_hint="Verify SQL syntax and database permissions.",
            ) from e
        finally:
            cursor.close()


def execute_query(
    profile: Dict[str, Any],
    sql: str,
    params: Optional[Sequence[Any]] = None,
    read_only: bool = True,
    chunk_size: int = 1000,
    read_timeout: int = 30,
) -> Tuple[List[str], Generator[List[Dict[str, Any]], None, None]]:
    """Execute a query and return buffered chunks.

    Note: buffers all fetched chunks before closing the connection.
    Prefer ``stream_query()`` for large result sets.
    """
    with stream_query(
        profile,
        sql,
        params=params,
        read_only=read_only,
        chunk_size=chunk_size,
        read_timeout=read_timeout,
    ) as (column_names, chunks):
        all_chunks = list(chunks)
    return column_names, (c for c in all_chunks)


def test_connection(profile: Dict[str, Any]) -> Tuple[bool, str, float]:
    """Test MySQL connection and measure round-trip latency.

    Returns:
        (success, server_version, latency_ms)
    """
    t0 = time.perf_counter()
    with get_connection(profile, read_only=True, timeout=5) as conn:
        cursor = conn.cursor()
        try:
            cursor.execute("SELECT VERSION()")
            row = cursor.fetchone()
            version = row[0] if row else "unknown"
            latency = (time.perf_counter() - t0) * 1000.0
            return True, str(version), latency
        finally:
            cursor.close()
