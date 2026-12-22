package logging

import (
	"context"
	"log/slog"
	"slices"
)

type attrsKey struct{} // Why not "attrs"? A string key can collide with another package using "attrs". An unexported 
// struct type can't be referenced outside package logging, and takes 0 bytes.

// With returns a copy of ctx that carries attrs. Loggers made by new add them to every line logged with taht context 
// through methods like InfoContext
func With(ctx context.Context, attrs ...slog.Attr) context.Context{
	// Grabs any tags already in ctx (prev) and makes a new combined slice (slices.Concat) so a second logging. With call adds tags instead of overwriting the first ones.
	prev, _:=ctx.Value(attrsKey{}).([]slog.Attr)
	return context.WithValue(ctx, attrsKey{}, slices.Concat(prev, attrs))
} 

// contextHandler adds the attributes stored by With to each record, and then passes it onto the real handler.
type contextHandler struct{
	slog.Handler
}

// Go's built-in printer (TextHandler/JSONHandler) doesn't know how to open the backpack — it only prints the message you hand it.
//contextHandler.Handle(ctx, r) is just the middleman that opens the ctx backpack, grabs the sticky notes, 
// and tapes them onto the log before the printer prints it.

// so with function will put the request id and all in the attrskey's value and then handler will convert whats in that 
// pocket to a variable r which will then be printed
func (h contextHandler) Handle(ctx context.Context, r slog.Record) error {
	//Because we wrote func (h contextHandler) Handle(...), Go runs ours instead of the real printer's Handle. Ours acts as a middleman:
	if attrs, ok :=ctx.Value(attrsKey{}).([]slog.Attr); ok{ 
		// Entering your Handle(ctx, r), r already contains: time=17:24:00 level=INFO msg=paid amount=500 (plus service=wallet version=dev from New)
		//r.AddAttrs(attrs...) adds whatever was in ctx: + request_id=pay-7
		r.AddAttrs(attrs...)
	}
	return h.Handler.Handle(ctx,r) 
	//h.Handler.Handle(ctx, r) prints the whole thing to os.Stdout: time=17:24:00 level=INFO msg=paid service=wallet version=dev amount=500 request_id=pay-7
}

// WithAttrs and WithGroups must wrap their result too. The embeded methods would return bare inner handler, and logger.With would drop our wrapper

// WithAttrs and WithGroup re-wrap the inner handler in contextHandler so calling
// logger.With(...) doesn't drop our wrapper and stop reading tags from ctx.

func (h contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler{
	// Remember logging.New calls .With("service", ...) at startup! Under the hood, .With(...) calls handler.WithAttrs(...).
	return contextHandler{h.Handler.WithAttrs(attrs)}
}

func (h contextHandler) WithGroup(name string) slog.Handler{
	return contextHandler{h.Handler.WithGroup(name)}
}
