package connection

import (
	"database/sql"
	"database/sql/driver"
)

// Discard closes the physical connection instead of returning it to the pool.
func Discard(c *sql.Conn) {
	_ = c.Raw(func(any) error { return driver.ErrBadConn })
	_ = c.Close()
}
