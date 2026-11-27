package gormgen

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateValidatesTheContext(t *testing.T) {
	t.Run("empty dir", func(t *testing.T) {
		_, err := Generate(&Context{ModulePath: "example.com/lib"})
		assert.ErrorContains(t, err, "the directory is empty")
	})

	t.Run("empty module path", func(t *testing.T) {
		_, err := Generate(&Context{Dir: t.TempDir()})
		assert.ErrorContains(t, err, "the module path is empty")
	})

	t.Run("same package names", func(t *testing.T) {
		_, err := Generate(&Context{
			Dir: t.TempDir(), ModulePath: "example.com/lib",
			ModelPkg: "same", QueryPkg: "same",
		})
		assert.ErrorContains(t, err, "cannot have the same name")
	})

	t.Run("no database", func(t *testing.T) {
		_, err := Generate(&Context{Dir: t.TempDir(), ModulePath: "example.com/lib"})
		assert.ErrorContains(t, err, "the database user is required")
	})

	t.Run("invalid table pattern", func(t *testing.T) {
		_, err := Generate(&Context{
			Dir: t.TempDir(), ModulePath: "example.com/lib",
			Source: Source{URL: "postgres://localhost/db"},
			Tables: []string{"user("},
		})
		assert.ErrorContains(t, err, `tables: invalid regular expression "user("`)
	})

	t.Run("invalid exclude pattern", func(t *testing.T) {
		_, err := Generate(&Context{
			Dir: t.TempDir(), ModulePath: "example.com/lib",
			Source:  Source{URL: "postgres://localhost/db"},
			Exclude: []string{"["},
		})
		assert.ErrorContains(t, err, `exclude: invalid regular expression "["`)
	})
}

func TestContextDefaults(t *testing.T) {
	dir := t.TempDir()
	ctx := &Context{Dir: dir, ModulePath: "git.bwdevops.com/cg-platform-v4/lib/common",
		Source: Source{URL: "postgres://localhost/db"}}

	assert.NoError(t, ctx.validate())

	assert.Equal(t, DefaultModelPkg, ctx.ModelPkg)
	assert.Equal(t, DefaultQueryPkg, ctx.QueryPkg)
	assert.Equal(t, DefaultSchema, ctx.Source.Schema)
	assert.Equal(t, filepath.Join(dir, "model"), ctx.ModelDir())
	assert.Equal(t, filepath.Join(dir, "query"), ctx.QueryDir())
	assert.Equal(t, "git.bwdevops.com/cg-platform-v4/lib/common/model", ctx.ModelImportPath())
}

func TestContextCustomPackages(t *testing.T) {
	dir := t.TempDir()
	ctx := &Context{
		Dir: dir, ModulePath: "example.com/lib",
		ModelPkg: "wallet_model", QueryPkg: "query",
		Source: Source{URL: "postgres://localhost/db", Schema: "public"},
	}

	assert.NoError(t, ctx.validate())
	assert.Equal(t, "wallet_model", ctx.ModelPkg)
	assert.Equal(t, "example.com/lib/wallet_model", ctx.ModelImportPath())
}

func TestContextOutput(t *testing.T) {
	assert.Equal(t, os.Stdout, (&Context{}).output())

	var out bytes.Buffer
	fmt.Fprintf((&Context{Out: &out}).output(), "hello %d", 1)

	assert.Equal(t, "hello 1", out.String())
}

func TestWithoutGoWork(t *testing.T) {
	t.Run("GOWORK not set", func(t *testing.T) {
		restore, err := withoutGoWork()

		require.NoError(t, err)
		assert.Equal(t, "off", os.Getenv("GOWORK"))
		restore()
		assert.Empty(t, os.Getenv("GOWORK"))
	})

	t.Run("GOWORK already set", func(t *testing.T) {
		t.Setenv("GOWORK", "/tmp/go.work")

		restore, err := withoutGoWork()

		require.NoError(t, err)
		assert.Equal(t, "/tmp/go.work", os.Getenv("GOWORK"))
		restore()
		assert.Equal(t, "/tmp/go.work", os.Getenv("GOWORK"))
	})
}

func TestTypeMap(t *testing.T) {
	m := typeMap()

	for typ, want := range map[string]string{
		"int8": "int64", "bigint": "int64",
		"int4": "int32", "integer": "int32", "int": "int32",
		"int2": "int32", "smallint": "int32",
		"numeric": "decimal.Decimal", "decimal": "decimal.Decimal",
	} {
		assert.Equal(t, want, m[typ](nil), typ)
	}
	// the other types follow the defaults of gorm gen.
	assert.NotContains(t, m, "varchar")
	assert.NotContains(t, m, "text")
}

func TestGenerateDoesNotCreateGoMod(t *testing.T) {
	// the validation runs before anything else, so no database is needed to
	// tell that an invalid context leaves the directory untouched.
	dir := t.TempDir()

	_, err := Generate(&Context{Dir: dir, ModulePath: "example.com/lib", Tables: []string{"("}})

	assert.Error(t, err)
	assert.NoFileExists(t, filepath.Join(dir, "go.mod"))
	assert.Empty(t, listDir(t, dir))
}

func listDir(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestSourceDSN(t *testing.T) {
	t.Run("full connection string wins", func(t *testing.T) {
		source := Source{URL: "postgres://user:pass@localhost:5433/db?sslmode=require", Host: "ignored"}

		assert.Equal(t, source.URL, source.DSN())
		assert.NoError(t, source.Validate())
	})

	t.Run("built from the parts", func(t *testing.T) {
		source := Source{Host: "db.internal", Port: "6543", User: "pulsar", Password: "p%ss", DBName: "gc_v4",
			SSLMode: "require"}

		assert.Equal(t, "host=db.internal port=6543 user=pulsar password=p%ss dbname=gc_v4 sslmode=require", source.DSN())
		assert.NoError(t, source.Validate())
	})

	t.Run("defaults", func(t *testing.T) {
		source := Source{User: "u", DBName: "d", Schema: "public"}

		assert.Equal(t, "host=127.0.0.1 port=5432 user=u password= dbname=d sslmode=disable", source.DSN())
	})

	t.Run("the schema sets the search path unless it is public", func(t *testing.T) {
		withSchema := Source{User: "u", DBName: "d", Host: "h", Port: "1", SSLMode: "disable", Schema: "tenant"}
		assert.Equal(t, "host=h port=1 user=u password= dbname=d sslmode=disable search_path=tenant", withSchema.DSN())

		public := withSchema
		public.Schema = "public"
		assert.Equal(t, "host=h port=1 user=u password= dbname=d sslmode=disable", public.DSN())
	})

	t.Run("values with spaces or quotes are quoted", func(t *testing.T) {
		source := Source{Host: "db host", User: `u'ser`, Password: `pa\ss'`, DBName: `my db`, Port: "1", SSLMode: "disable"}

		dsn := source.DSN()
		assert.Equal(t, `host='db host' port=1 user='u\'ser' password='pa\\ss\'' dbname='my db' sslmode=disable`, dsn)
		assert.True(t, strings.HasPrefix(dsn, "host='db host'"))
	})

	t.Run("validation", func(t *testing.T) {
		assert.ErrorContains(t, Source{}.Validate(), "the database user is required")
		assert.ErrorContains(t, Source{User: "u"}.Validate(), "the database name is required")
	})
}

func TestCompilePatterns(t *testing.T) {
	t.Run("patterns match the whole table name", func(t *testing.T) {
		include, err := CompilePatterns("tables", []string{" user ", "order_.*"})

		require.NoError(t, err)
		// "user" matches the table user only, "order_.*" matches order_item but not orders.
		assert.Equal(t, []string{"user", "order_item"}, FilterTables(
			[]string{"user", "user_order", "order_item", "orders"}, include, nil))
	})

	t.Run("empty patterns are skipped", func(t *testing.T) {
		include, err := CompilePatterns("tables", []string{"", "  "})

		require.NoError(t, err)
		assert.Empty(t, include)
		// an empty selection takes every table.
		assert.Equal(t, []string{"a", "b"}, FilterTables([]string{"a", "b"}, include, nil))
	})

	t.Run("invalid pattern", func(t *testing.T) {
		_, err := CompilePatterns("exclude", []string{"a(b"})

		assert.ErrorContains(t, err, `exclude: invalid regular expression "a(b"`)
	})
}

func TestFilterTables(t *testing.T) {
	include, err := CompilePatterns("", []string{".*"})
	require.NoError(t, err)
	exclude, err := CompilePatterns("", []string{".*_log$", "^tmp_.*"})
	require.NoError(t, err)

	assert.Equal(t, []string{"user", "order"}, FilterTables(
		[]string{"user", "user_log", "tmp_x", "order", "login_log"}, include, exclude))

	// without an include list every table is taken, the exclude list still applies.
	assert.Equal(t, []string{"user", "order"}, FilterTables(
		[]string{"user", "user_log", "order"}, nil, exclude))
	assert.Equal(t, []string{"user", "user_log"}, FilterTables([]string{"user", "user_log"}, nil, nil))
}
