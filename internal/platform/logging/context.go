package logging

import (
	"context"
	"log/slog"
	"slices"
)

type attrsKey struct{}

// With returns a copy of ctx that carries attrs. Loggers made by new add them to every line logged with taht context 
// through methods like InfoContext
func With (ctx context.Context, attrs ...slog.Attr) context.Context{
	prev, _:=ctx.Value(attrsKey{}).([]slog.Attr) // safely grabs any attributes already stored in ctx so a second logging.With call adds to them instead of overwriting them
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
	if attrs, ok :=ctx.Value(attrsKey{}).([]slog.Attr); ok{ 
		// "Open the ctx backpack and grab whatever is in the attrsKey{} pocket."
		// Go gives it back as a generic any box because it doesn't know what's inside.
		//.([]slog.Attr) → "Open that box and treat it as a list of log tags ([]slog.Attr)."
		//If the pocket had log tags inside → ok is true and attrs is that list.
		//If the pocket was empty → ok is false and the if safely skips.
		r.AddAttrs(attrs...)
	}
	return h.Handler.Handle(ctx,r)
}

// WithAttrs and WithGroups must wrap their result too. The embeded methods would return bare inner handler, and logger.With would drop our wrapper

// WithAttrs and WithGroup re-wrap the inner handler in contextHandler so calling
// logger.With(...) doesn't drop our wrapper and stop reading tags from ctx.

func (h contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler{
	return contextHandler{h.Handler.WithAttrs(attrs)}
}

func (h contextHandler) WithGroup(name string) slog.Handler{
	return contextHandler{h.Handler.WithGroup(name)}
}
