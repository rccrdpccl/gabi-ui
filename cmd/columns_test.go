package main

import (
	"reflect"
	"testing"

	"github.com/lib/pq/oid"
)

func TestInferColumnKindsDatabaseListing(t *testing.T) {
	headers := []string{"did", "name", "datallowconn", "cancreate", "is_template"}
	data := Results{
		{"13757", "postgres", "t", "true", "f"},
		{"16384", "app", "t", "false", "f"},
	}

	kinds := inferColumnKinds(headers, data)
	want := []colKind{kindInt4, kindText, kindBool, kindBool, kindBool}
	if !reflect.DeepEqual(kinds, want) {
		t.Fatalf("kinds = %v, want %v", kinds, want)
	}

	_, rows := typedResult(headers, data)
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}

	postgresDID, ok := rows[0][0].(int32)
	if !ok {
		t.Fatalf("did type %T, want int32", rows[0][0])
	}
	appDID, ok := rows[1][0].(int32)
	if !ok {
		t.Fatalf("did type %T, want int32", rows[1][0])
	}
	const lastSystemOID int32 = 16383
	if postgresDID > lastSystemOID {
		t.Fatalf("postgres did %d should be a system object", postgresDID)
	}
	if appDID <= lastSystemOID {
		t.Fatalf("app did %d unexpectedly treated as a system object", appDID)
	}
	if _, ok := rows[0][2].(bool); !ok {
		t.Fatalf("datallowconn type %T, want bool", rows[0][2])
	}
}

func TestTypedResultColumnOIDs(t *testing.T) {
	headers := []string{"did", "name", "datallowconn"}
	data := Results{{"1", "postgres", "f"}}

	table, _ := typedResult(headers, data)
	if table[0].Oid != oid.T_int4 {
		t.Fatalf("did oid = %d, want int4 (%d)", table[0].Oid, oid.T_int4)
	}
	if table[1].Oid != oid.T_text {
		t.Fatalf("name oid = %d, want text (%d)", table[1].Oid, oid.T_text)
	}
	if table[2].Oid != oid.T_bool {
		t.Fatalf("datallowconn oid = %d, want bool (%d)", table[2].Oid, oid.T_bool)
	}
}

func TestInferColumnKindMixedAndEmpty(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   colKind
	}{
		{name: "ints", values: []string{"1", "2", "16384"}, want: kindInt4},
		{name: "ints with blanks", values: []string{"1", "", "2"}, want: kindInt4},
		{name: "bool t/f", values: []string{"t", "f"}, want: kindBool},
		{name: "bool true/false", values: []string{"true", "FALSE"}, want: kindBool},
		{name: "text", values: []string{"postgres", "app"}, want: kindText},
		{name: "mixed int and text", values: []string{"1", "postgres"}, want: kindText},
		{name: "zero one stay int not bool", values: []string{"0", "1"}, want: kindInt4},
		{name: "too big for int4", values: []string{"3000000000"}, want: kindText},
		{name: "all empty", values: []string{"", ""}, want: kindText},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := inferColumnKind(tt.values); got != tt.want {
				t.Fatalf("inferColumnKind(%v) = %v, want %v", tt.values, got, tt.want)
			}
		})
	}
}

func TestConvertValueNulls(t *testing.T) {
	if got := convertValue(kindInt4, ""); got != nil {
		t.Fatalf("empty int4 = %v, want nil", got)
	}
	if got := convertValue(kindBool, ""); got != nil {
		t.Fatalf("empty bool = %v, want nil", got)
	}
	if got := convertValue(kindText, ""); got != "" {
		t.Fatalf("empty text = %v, want empty string", got)
	}
}
