// Command dbn-seed fills a disposable test server with synthetic data for the
// end-to-end tests and measurements. It drops and recreates the databases
// nyawit_shop and nyawit_big, and refuses any host other than this computer.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/microsoft/go-mssqldb"
)

func main() {
	engine := flag.String("engine", "mysql", "mysql or sqlserver")
	port := flag.Int("port", 13384, "port on localhost")
	rows := flag.Int("rows", 0, "rows of nyawit_big.dbo.events / nyawit_big.events (0 skips the database)")
	tables := flag.Int("tables", 0, "extra empty tables in nyawit_big")
	flag.Parse()
	if err := run(*engine, *port, *rows, *tables); err != nil {
		fmt.Fprintln(os.Stderr, "dbn-seed:", err)
		os.Exit(1)
	}
}

type seeder struct {
	c    *sql.Conn
	ctx  context.Context
	tsql bool
}

func (s seeder) do(q ...string) error {
	for _, x := range q {
		if _, err := s.c.ExecContext(s.ctx, x); err != nil {
			return fmt.Errorf("%.80s: %w", x, err)
		}
	}
	return nil
}

func run(engine string, port, rows, tables int) error {
	pw := os.Getenv("DBN_PASSWORD")
	if pw == "" {
		return fmt.Errorf("set DBN_PASSWORD")
	}
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Minute)
	defer stop()
	drv, dsn := "mysql", fmt.Sprintf("root:%s@tcp(127.0.0.1:%d)/?tls=skip-verify", pw, port)
	if engine == "sqlserver" {
		drv, dsn = "sqlserver", fmt.Sprintf("sqlserver://sa:%s@127.0.0.1:%d?encrypt=true&TrustServerCertificate=true", pw, port)
	}
	db, err := sql.Open(drv, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	c, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	s := seeder{c, ctx, engine == "sqlserver"}
	if err := s.shop(); err != nil {
		return err
	}
	if rows > 0 || tables > 0 {
		return s.big(rows, tables)
	}
	return nil
}

func (s seeder) fresh(db string) error {
	if s.tsql {
		return s.do("USE master", "IF DB_ID('"+db+"') IS NOT NULL BEGIN ALTER DATABASE "+db+" SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE "+db+" END",
			"CREATE DATABASE "+db, "ALTER DATABASE "+db+" SET RECOVERY SIMPLE", "USE "+db)
	}
	return s.do("DROP DATABASE IF EXISTS "+db, "CREATE DATABASE "+db+" CHARACTER SET utf8mb4", "USE "+db)
}

func (s seeder) shop() error {
	if err := s.fresh("nyawit_shop"); err != nil {
		return err
	}
	ddl := []string{
		"CREATE TABLE customers (id INT AUTO_INCREMENT PRIMARY KEY, name VARCHAR(100) NOT NULL, email VARCHAR(200) NULL, note TEXT NULL, balance DECIMAL(20,4) NOT NULL DEFAULT 0, big_id BIGINT NOT NULL, profile JSON NULL, photo VARBINARY(64) NULL, created_at DATETIME(3) NOT NULL, UNIQUE KEY uq_email (email)) COMMENT='People who buy things'",
		"CREATE TABLE orders (id INT AUTO_INCREMENT PRIMARY KEY, customer_id INT NOT NULL, status VARCHAR(20) NOT NULL, total DECIMAL(12,2) NOT NULL, KEY ix_status (status), CONSTRAINT fk_orders_customer FOREIGN KEY (customer_id) REFERENCES customers (id) ON DELETE CASCADE)",
		"CREATE TABLE log_lines (line VARCHAR(200) NULL)",
		"CREATE TABLE stock (item VARCHAR(40) NULL, shelf VARCHAR(10) NULL, qty INT NULL, weight DOUBLE NULL)", // no key at all
		"CREATE TABLE empty_table (id INT PRIMARY KEY)",
		"CREATE VIEW open_orders AS SELECT id, customer_id, total FROM orders WHERE status = 'open'",
		"CREATE PROCEDURE add_note(IN cid INT, IN txt TEXT) UPDATE customers SET note = txt WHERE id = cid",
	}
	if s.tsql {
		ddl = []string{
			"CREATE TABLE customers (id INT IDENTITY PRIMARY KEY, name NVARCHAR(100) NOT NULL, email NVARCHAR(200) NULL, note NVARCHAR(MAX) NULL, balance DECIMAL(20,4) NOT NULL DEFAULT 0, big_id BIGINT NOT NULL, profile NVARCHAR(MAX) NULL, photo VARBINARY(64) NULL, created_at DATETIME2(3) NOT NULL)",
			"CREATE UNIQUE INDEX uq_email ON customers (email) WHERE email IS NOT NULL",
			"CREATE TABLE orders (id INT IDENTITY PRIMARY KEY, customer_id INT NOT NULL, status NVARCHAR(20) NOT NULL, total DECIMAL(12,2) NOT NULL, CONSTRAINT fk_orders_customer FOREIGN KEY (customer_id) REFERENCES customers (id) ON DELETE CASCADE)",
			"CREATE INDEX ix_status ON orders (status)",
			"CREATE TABLE log_lines (line NVARCHAR(200) NULL)",
			"CREATE TABLE stock (item NVARCHAR(40) NULL, shelf NVARCHAR(10) NULL, qty INT NULL, weight FLOAT NULL)",
			"CREATE TABLE empty_table (id INT PRIMARY KEY)",
			"CREATE VIEW open_orders AS SELECT id, customer_id, total FROM orders WHERE status = 'open'",
			"CREATE PROCEDURE add_note @cid INT, @txt NVARCHAR(MAX) AS UPDATE customers SET note = @txt WHERE id = @cid",
		}
	}
	if err := s.do(ddl...); err != nil {
		return err
	}
	n, x := "", "0xDEADBEEF"
	if s.tsql {
		n = "N"
	}
	// Row 1-4 hold the awkward values; the rest is filler.
	var v, o, l []string
	add := func(name, email, note, bal, big, prof, photo string) {
		v = append(v, fmt.Sprintf("(%s, %s, %s, %s, %s, %s, %s, '2026-01-02 03:04:05.678')", name, email, note, bal, big, prof, photo))
	}
	add(n+"'Siti Nurhaliza 🌾'", "'siti@example.test'", "''", "9999999999999999.9999", "9007199254740993", `'{"level": 9007199254740993, "tags": ["a","b"]}'`, x)
	add(n+"'O''Brien; DROP TABLE customers;--'", "NULL", "NULL", "-0.0001", "-9223372036854775808", "NULL", "NULL")
	add(n+"'<img src=x onerror=alert(1)>'", "'html@example.test'", n+"'line one\nline two'", "1.5000", "3", "'[]'", "NULL")
	add(n+"'日本語 العربية'", "'=cmd@example.test'", "'=1+1'", "2.0000", "4", "NULL", "NULL")
	for i := 5; i <= 1000; i++ {
		add(fmt.Sprintf("'Customer %04d'", i), fmt.Sprintf("'c%d@example.test'", i), "NULL", fmt.Sprintf("%d.2500", i), fmt.Sprint(i), "NULL", "NULL")
	}
	for i := 1; i <= 900; i++ {
		o = append(o, fmt.Sprintf("(%d, '%s', %d.99)", i%500+1, []string{"open", "paid", "sent"}[i%3], i))
		l = append(l, fmt.Sprintf("('line %d')", i))
	}
	return s.do("INSERT INTO customers (name, email, note, balance, big_id, profile, photo, created_at) VALUES "+strings.Join(v, ","),
		"INSERT INTO orders (customer_id, status, total) VALUES "+strings.Join(o, ","), "INSERT INTO log_lines (line) VALUES "+strings.Join(l, ","),
		"INSERT INTO stock (item, shelf, qty, weight) VALUES ('Pupuk', 'A1', 10, 0.1), ('Pupuk', 'B2', 20, 0.1), ('Egrek', 'A1', 5, 2.5), ('Dodos', NULL, 7, 1.5), ('Helm', 'C3', 1, 0.3), ('Helm', 'C3', 1, 0.3)")
}

func (s seeder) big(rows, tables int) error {
	if err := s.fresh("nyawit_big"); err != nil {
		return err
	}
	if rows > 0 {
		q := []string{"CREATE TABLE events (id BIGINT PRIMARY KEY, kind VARCHAR(20) NOT NULL, amount DECIMAL(18,4) NOT NULL, payload VARCHAR(200) NOT NULL, at DATETIME NOT NULL)"}
		fill := "INSERT INTO events SELECT %d + n, CONCAT('kind-', n %% 17), n / 7.0, CONCAT('payload ', n, REPEAT('x', n %% 80)), DATE_ADD('2026-01-01', INTERVAL n SECOND) FROM (WITH RECURSIVE d AS (SELECT 0 AS i UNION ALL SELECT i + 1 FROM d WHERE i < 99) SELECT a.i * 1000 + b.i * 10 + c.i + 1 AS n FROM d a, d b, d c WHERE c.i < 10) t WHERE n <= %d"
		if s.tsql {
			fill = "INSERT INTO events WITH (TABLOCK) SELECT %d + n, CONCAT('kind-', n %% 17), n / 7.0, CONCAT('payload ', n, REPLICATE('x', n %% 80)), DATEADD(SECOND, n, '2026-01-01') FROM (SELECT TOP 100000 CAST(ROW_NUMBER() OVER (ORDER BY (SELECT 1)) AS INT) AS n FROM sys.all_columns a CROSS JOIN sys.all_columns b) t WHERE n <= %d"
		}
		for at := 0; at < rows; at += 100000 {
			q = append(q, fmt.Sprintf(fill, at, min(100000, rows-at)))
		}
		if err := s.do(q...); err != nil {
			return err
		}
	}
	for i := range tables {
		if err := s.do(fmt.Sprintf("CREATE TABLE t%05d (id INT PRIMARY KEY, a VARCHAR(10) NULL)", i)); err != nil {
			return err
		}
	}
	return nil
}
