package main

import (
	"context"
	"sync/atomic"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// host connects the facade to the Wails runtime.
type host struct {
	ctx atomic.Pointer[context.Context]
}

func newHost() *host { return &host{} }

func (h *host) set(ctx context.Context) { h.ctx.Store(&ctx) }

func (h *host) Emit(event string, data any) {
	if c := h.ctx.Load(); c != nil {
		runtime.EventsEmit(*c, event, data)
	}
}

func (h *host) WindowSize() (int, int, bool) {
	c := h.ctx.Load()
	if c == nil {
		return 0, 0, false
	}
	w, ht := runtime.WindowGetSize(*c)
	return w, ht, runtime.WindowIsMaximised(*c)
}

func (h *host) Quit() {
	if c := h.ctx.Load(); c != nil {
		runtime.Quit(*c)
	}
}
