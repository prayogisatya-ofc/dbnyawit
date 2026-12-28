# 1. Library versions may differ from the PRD

Accepted. The product owner allowed any suitable versions. The project uses current stable releases, pinned in `go.mod` and `package-lock.json`: Go 1.27, Wails 2.17.2, go-sql-driver/mysql 1.10.2, go-mssqldb 1.12.0, React 19 and TypeScript 6.

The risk is old servers. MySQL 5.7 and SQL Server 2017 pass all tests with these drivers. SQL Server 2014 and 2016 could not be tested and are listed as untested.
