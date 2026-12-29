package app

import (
	"fmt"
	"slices"
	"sync"

	"dbnyawit/internal/domain"
	"dbnyawit/internal/rowedit"
)

const (
	maxUndos     = 100
	maxUndoBytes = 64 << 20
)

// undoList keeps the old values of recent saves in memory only. The oldest go
// first when there are too many.
type undoList struct {
	mu   sync.Mutex
	seq  int
	list []undoEntry
}

type undoEntry struct {
	id, server string
	undo       *rowedit.Undo
}

// server tells where a save went. A profile can be changed to point elsewhere,
// and old values must never reach another server.
func server(p domain.Profile) string {
	return fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%d\x00%s\x00%d", p.ID, p.Engine, p.Host, p.Instance, p.Port, p.SSHHost, p.SSHPort)
}

func (l *undoList) add(server string, u *rowedit.Undo) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	id := fmt.Sprintf("undo-%d", l.seq)
	l.list = append(l.list, undoEntry{id, server, u})
	size := 0
	for i := len(l.list) - 1; i >= 0; i-- {
		size += l.list[i].undo.Bytes
		if size > maxUndoBytes || len(l.list)-i > maxUndos {
			l.list = slices.Clone(l.list[i+1:])
			break
		}
	}
	return id
}

func (l *undoList) get(id, server string) *rowedit.Undo {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range l.list {
		if e.id == id && e.server == server {
			return e.undo
		}
	}
	return nil
}

func (l *undoList) drop(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.list = slices.DeleteFunc(l.list, func(e undoEntry) bool { return e.id == id })
}
