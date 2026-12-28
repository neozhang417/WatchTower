package mysql

import (
	"reflect"
	"strconv"
	"testing"
)

func TestExpressionPreservesBindings(t *testing.T) {
	value := "O'Brien ? ; 中文 \\ 100%"
	raw := "payload.details[1].name = " + strconv.Quote(value) + " AND level IN (WARN,ERROR)"
	statement, args, err := Expression(raw)
	if err != nil || statement != "JSON_UNQUOTE(JSON_EXTRACT(extra,?)) = ? AND level IN (?,?)" || !reflect.DeepEqual(args, []any{"$.Payload.details[1].name", value, "WARN", "ERROR"}) {
		t.Fatal(statement, args, err)
	}
	for _, bad := range []string{"payload.[0] = name", "message LIKE abc", "private_column = 1", "payload.x[abc] = 1", "user = name;"} {
		if _, _, err := Expression(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
