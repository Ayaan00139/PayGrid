// Package logging sets up structured loggin with log/slog

package logging

import (
	"io"
	"log/slog"
)

// Options Configures a logger
type Options struct {
	Service string
	Version string
	Level   slog.Level // slog.Level sets the minimum severity of logs that actually get printed
	// In log/slog, the 4 levels (lowest → highest) are: slog.LevelDebug (-4) → slog.LevelInfo (0) → slog.LevelWarn (4) → slog.LevelError (8)
	Format string // "text" for humans, "json" for log collectors
}

// New Returns a logger to write to w. Every line carries the service name and version plus
// any attributes stored in the context with With.
func New(w io.Writer, o Options) *slog.Logger {
	opts := &slog.HandlerOptions{Level: o.Level}
	var h slog.Handler
	if o.Format == "json" {
		h = slog.NewJSONHandler(w, opts)
	} else {
		opts.ReplaceAttr = shorTime // stores the function so slog can run it on every log line later.
		h = slog.NewTextHandler(w, opts)
	}
	return slog.New(contextHandler{h}).With(
		slog.String("service", o.Service), 
		slog.String("version", o.Version), //Permanently bakes service=wallet version=dev into the logger so you don't repeat it on every
	)
}

// shortime prints only the time of the day. Someone reading a terminal doesnt need the date and time zone on every line, a log collector does.
func shorTime(groups []string, a slog.Attr) slog.Attr{
	if a.Key==slog.TimeKey && len(groups) ==0{
		a.Value = slog.StringValue(a.Value.Time().Format("15:04:05.000"))
	}
	return a
} 

// ParseLevel parses debug, info, warn or error, in upper or lower case.

// Env vars are always strings (like "debug" or "INFO"), but logging.Options.Level needs a slog.Level (an integer type) So ParseLevel converts 
// that string into a slog.Level using l.UnmarshalText([]byte(s)) (built into slog.Level, case-insensitive, errors on invalid text).
func ParseLevel(s string) (slog.Level, error){
	var l slog.Level
	err:=l.UnmarshalText([]byte(s))
	return l, err
}
