package connection

import (
	"database/sql"
	"database/sql/driver"
)

// discard closes the physical connection instead of returning it to the pool.
func discard(c *sql.Conn) {
	_ = c.Raw(func(any) error { return driver.ErrBadConn })
	_ = c.Close()
}
