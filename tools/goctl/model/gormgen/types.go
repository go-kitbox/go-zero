package gormgen

import "gorm.io/gorm"

// typeMap maps the PostgreSQL types to Go types.
// The keys are the type names the driver reports, udt_name such as int8, int4,
// int2 and numeric, not the SQL names such as bigint, integer and decimal.
// The types missing from the map follow the defaults of gorm gen.
func typeMap() map[string]func(gorm.ColumnType) string {
	m := make(map[string]func(gorm.ColumnType) string)
	set := func(goType string, types ...string) {
		f := func(gorm.ColumnType) string { return goType }
		for _, typ := range types {
			m[typ] = f
		}
	}

	// int8 is int64: auto-increment primary keys and ids of ledgers grow beyond int32.
	set("int64", "int8", "bigint")
	// int4 and int2 are int32.
	set("int32", "int4", "integer", "int", "int2", "smallint")
	// numeric is decimal.Decimal, amounts are never floats.
	set("decimal.Decimal", "numeric", "decimal")

	return m
}
