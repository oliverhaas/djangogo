package djangotest

import (
	"context"

	"github.com/oliverhaas/djangogo/orm"
)

// ConstraintInfo describes a constraint or an index of a table, an entry of
// the result of Django's connection.introspection.get_constraints.
type ConstraintInfo = orm.ConstraintInfo

// Constraints returns the constraints and the indexes of table by name, as
// DB.Constraints does. An error fails the test.
func Constraints(t TB, db *orm.DB, table string) map[string]ConstraintInfo {
	t.Helper()
	out, err := db.Constraints(context.Background(), table)
	if err != nil {
		t.Fatalf("constraints of %s: %v", table, err)
	}
	return out
}
