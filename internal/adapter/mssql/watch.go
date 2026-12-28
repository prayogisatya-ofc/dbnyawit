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

// attempt is one Connect call.
type attempt struct {
	ctx  context.Context
	conn *watchedConn
	stop func() bool
}

func (c connector) Connect(ctx context.Context) (driver.Conn, error) {
	at := &attempt{ctx: ctx, stop: func() bool { return true }}
	dc, err := c.Connector.Connect(context.WithValue(ctx, slotKey{}, at))
	inTime := at.stop()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	if !inTime { // the deadline closed the socket just as the login finished
		_ = dc.Close()
		return nil, ctx.Err()
	}
	if w := at.conn; w != nil {
		c.live.Store(dc, w)
		go func() { <-w.dead; c.live.Delete(dc) }()
	}
	return dc, nil
}

func watchDialer(dial dialer) dialer {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := dial(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		w := &watchedConn{Conn: c, dead: make(chan struct{})}
		if at, ok := ctx.Value(slotKey{}).(*attempt); ok {
			at.conn = w
			// The driver ignores the context during TLS and login. Closing the
			// socket is the only way to end those reads in time.
			at.stop = context.AfterFunc(at.ctx, func() { _ = w.Close() })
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
