# Supported databases

Drivers: go-sql-driver/mysql 1.10.2 and microsoft/go-mssqldb 1.12.0. Test date: 2026-12-28. Client: Ubuntu 24.04 x64. Servers: the official Linux images in `tests/docker-compose.yml`.

| Server | Status | TLS used in the tests |
| --- | --- | --- |
| MySQL 8.4 | Tested | Verified against a private CA |
| MySQL 8.0 | Tested | Encrypted, certificate not verified |
| MySQL 5.7 | Tested | Needs "Old servers: RSA key exchange" |
| MariaDB 11.4 | Tested | Verified against a private CA |
| MariaDB 10.11 | Tested | None; the image has no certificate |
| MariaDB 10.6 | Tested | None; the image has no certificate |
| SQL Server 2022 | Tested | Verified against a private CA |
| SQL Server 2019 | Tested | Encrypted, certificate not verified |
| SQL Server 2017 | Tested | Encrypted, certificate not verified |
| SQL Server 2016, 2014 | Untested | |
| Named instance, dynamic port | Partial | Stand-in for the SQL Server Browser |
| SQL Server Express, Azure SQL | Untested | |

"Tested" means that the integration tests passed on that server: connecting, metadata, exact values, parameters, transactions, session affinity, cancelling, several result sets, paging, row edits, the table designer, export and import, script files, sessions and plans. The browser tests run on MySQL 8.4 and SQL Server 2022 only.

## Checking your own server

Use an authorized, non-production server and an empty scratch database. The command creates and drops tables named `dbn_poc_*`.

```sh
DBN_PASSWORD='…' go run ./cmd/dbn-poc -engine sqlserver -host HOST -user USER -database SCRATCH
```

If SQL Server 2014 refuses the TLS connection, install its TLS 1.2 update first. The setting "Old servers" allows TLS 1.0 for one profile; use it only when the server cannot be updated.

## Differences

- MySQL 5.7 accepts CHECK constraints and ignores them, so none are shown.
- MySQL and MariaDB have no schemas below a database.
- Cancelling uses `KILL QUERY` on a second connection for MySQL and MariaDB, and the attention signal for SQL Server.
