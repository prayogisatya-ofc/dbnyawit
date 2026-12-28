package mssql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net"
	"os"
	"sync"
	"time"

	ms "github.com/microsoft/go-mssqldb"
)

// go-mssqldb v1.12.0 does not queue a message when the network fails while a
// batch runs, so ReturnMessage.Message would block for ever. watchedConn
// reports the loss, and Run stops waiting.
type watchedConn struct {
	net.Conn
	once sync.Once
	dead chan struct{}
}

func (w *watchedConn) fail() { w.once.Do(func() { close(w.dead) }) }

func (w *watchedConn) Read(b []byte) (int, error) {
	n, err := w.Conn.Read(b)
	if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
		w.fail()
	}
	return n, err
}

func (w *watchedConn) Close() error {
	w.fail()
	return w.Conn.Close()
}

type slotKey struct{}

type connector struct {
	*ms.Connector
	live *sync.Map // driver.Conn → *watchedConn
}

func (c connector) Connect(ctx context.Context) (driver.Conn, error) {
	var slot *watchedConn
	dc, err := c.Connector.Connect(context.WithValue(ctx, slotKey{}, &slot))
	if err == nil && slot != nil {
		c.live.Store(dc, slot)
		go func() { <-slot.dead; c.live.Delete(dc) }()
	}
	return dc, err
}

func watchDialer(dial dialer) dialer {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := dial(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		w := &watchedConn{Conn: c, dead: make(chan struct{})}
		if slot, ok := ctx.Value(slotKey{}).(**watchedConn); ok {
			*slot = w
		}
		return w, nil
	}
}

// aliveContext is cancelled shortly after the connection dies, which leaves
// time to read messages that already arrived.
func (a *Adapter) aliveContext(ctx context.Context, c *sql.Conn) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	_ = c.Raw(func(dc any) error {
		if w, ok := a.live.Load(dc); ok {
			go func() {
				select {
				case <-w.(*watchedConn).dead:
					time.Sleep(200 * time.Millisecond)
					cancel()
				case <-ctx.Done():
				}
			}()
		}
		return nil
	})
	return ctx, cancel
}
