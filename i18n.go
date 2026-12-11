package main

import (
	"fmt"

	"github.com/egoist/mygo/i18n"
	"github.com/zc310/text-viewer/locales"
)

var translations = locales.Catalog

// Say connects messages to MyGo's locale tracking, including labels created
// once by retained views. Named arguments follow ICU MessageFormat.
func tr(key string, args ...any) string {
	values := make(map[string]any, len(args)/2)
	for i := 0; i+1 < len(args); i += 2 {
		values[args[i].(string)] = args[i+1]
	}
	return i18n.Say(func(locale string) string {
		return translations.Format(locale, key, values)
	})
}

// Keep message keys and arguments so an existing status/error can be rendered
// in the new language after a locale switch.
type notice struct {
	key  string
	args []any
	err  error
}

func (n notice) text() string {
	if n.err != nil {
		return n.err.Error()
	}
	return tr(n.key, n.args...)
}

type localizedError struct {
	key   string
	args  []any
	cause error
}

func (e *localizedError) Error() string {
	text := tr(e.key, e.args...)
	if e.cause != nil {
		return fmt.Sprintf("%s: %v", text, e.cause)
	}
	return text
}

func (e *localizedError) Unwrap() error { return e.cause }

func textError(key string, args ...any) error {
	return &localizedError{key: key, args: args}
}

func wrapTextError(err error, key string, args ...any) error {
	return &localizedError{key: key, args: args, cause: err}
}
