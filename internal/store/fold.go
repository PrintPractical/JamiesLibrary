package store

import (
	"database/sql/driver"
	"strings"

	"modernc.org/sqlite"
)

// Fold lower-cases s for a case-insensitive comparison of any script, which
// SQLite's own LIKE and NOCASE do for ASCII only. The database has it as the
// SQL function fold(), so a query folds a column and what was typed alike.
func Fold(s string) string {
	return strings.ToLower(strings.ToUpper(s))
}

func init() {
	RegisterTextFunc("fold", Fold)
}

// RegisterTextFunc gives every database opened afterwards the SQL function
// name(text), which returns f of its argument; a value that is not text comes
// back as it is. f must always return the same for the same text. Call it from
// a package's init: it panics if the name is taken.
func RegisterTextFunc(name string, f func(string) string) {
	sqlite.MustRegisterDeterministicScalarFunction(name, 1,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			switch v := args[0].(type) {
			case string:
				return f(v), nil
			case []byte:
				return f(string(v)), nil
			default:
				return v, nil
			}
		})
}
