# Migration checksum mismatch

The application refuses to start if an applied migration's checksum differs from the embedded migration file. An error mentioning a possible line-ending difference means that a hash matches an LF or CRLF version of the current file; it is a diagnostic, not proof that the SQL previously applied was equivalent. SQL strings can contain line breaks.

The repository's `.gitattributes` rule keeps migration files in LF form for new checkouts. It does not change an existing database or automatically repair existing checkout files. Do not edit a migration that has already run or overwrite its recorded checksum to bypass the check.

For an affected environment:

1. Stop and record the affected migration filename, deployed application version, and database environment. Do not publish connection details.
2. Arrange a verified backup and restore rehearsal before changing the database. Preserve the current database and any original source archives.
3. Identify the exact original migration bytes from the version that applied them, compare the recorded checksum with those bytes, and establish what SQL was actually applied. Review line endings and string literals as well as the resulting schema and data.
4. Rehearse any proposed recovery against an isolated restored copy. Have a qualified operator review the result and rollback plan before making production changes.
5. Record the evidence and decision. If the original bytes cannot be established, stop and investigate; the line-ending hint alone is insufficient.

No general-purpose automatic repair or production ledger update is provided. The initial mixed-checksum local test database has not been reconciled. Avoid changing the ledger or dropping schemas merely to make startup pass.
