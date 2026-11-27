package gormgen

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TestGeneratePostgres generates the code of real tables. It needs a PostgreSQL
// to connect to, so it only runs when GOCTL_TEST_PG_DSN holds a connection
// string. The tables it creates are dropped at the end.
func TestGeneratePostgres(t *testing.T) {
	dsn := os.Getenv("GOCTL_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("set GOCTL_TEST_PG_DSN to a PostgreSQL connection string to run this test")
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)

	const (
		userTable = "goctl_gen_user"
		logTable  = "goctl_gen_user_log"
	)
	require.NoError(t, db.Exec(`CREATE TABLE `+userTable+` (
		id bigserial PRIMARY KEY,
		name varchar(64) NOT NULL,
		nick_name varchar(64),
		balance numeric(14,4) NOT NULL DEFAULT 0,
		login_count integer NOT NULL DEFAULT 0,
		created_at timestamptz NOT NULL DEFAULT now(),
		deleted_at timestamptz
	)`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE `+logTable+` (
		id bigserial PRIMARY KEY,
		user_id bigint NOT NULL,
		note text
	)`).Error)
	t.Cleanup(func() {
		_ = db.Exec(`DROP TABLE IF EXISTS ` + logTable).Error
		_ = db.Exec(`DROP TABLE IF EXISTS ` + userTable).Error
	})

	// The directory is not a Go module yet and there is no go.mod anywhere:
	// gorm gen cannot find the import path of the model package, it has to
	// come from the module path of the context.
	root := t.TempDir()
	dir := filepath.Join(root, "lib", "lib-common")
	const modulePath = "git.bwdevops.com/cg-platform-v4/lib/common"

	t.Run("first generation", func(t *testing.T) {
		var out bytes.Buffer
		result, err := Generate(&Context{
			Dir:        dir,
			ModulePath: modulePath,
			Source:     Source{URL: dsn, Schema: "public"},
			Tables:     []string{userTable + ".*"},
			Out:        &out,
		})

		require.NoError(t, err, out.String())
		assert.ElementsMatch(t, []string{userTable, logTable}, result.Tables)
		assert.Empty(t, result.Pruned)

		assertFileExists(t, filepath.Join(dir, "model", userTable+".gen.go"))
		assertFileExists(t, filepath.Join(dir, "query", "gen.go"))
		assertFileExists(t, filepath.Join(dir, "query", userTable+".gen.go"))
		assertFileExists(t, filepath.Join(dir, "query", logTable+".gen.go"))
		// go.mod is never created.
		assert.NoFileExists(t, filepath.Join(dir, "go.mod"))
		assert.NoFileExists(t, filepath.Join(root, "go.mod"))

		model := readFile(t, filepath.Join(dir, "model", userTable+".gen.go"))
		t.Log(model)
		assert.Contains(t, model, "type GoctlGenUser struct")
		// the fields are aligned by gofmt, so the spaces between the parts vary
		assert.Regexp(t, `\bID\s+int64\b`, model)
		assert.Regexp(t, `\bName\s+string\b`, model)
		assert.Regexp(t, `\bBalance\s+decimal\.Decimal\b`, model)
		assert.Regexp(t, `\bLoginCount\s+int32\b`, model)
		// nullable columns are pointers, the json tags are lower camel case
		assert.Regexp(t, `\bNickName\s+\*string\b`, model)
		assert.Contains(t, model, `json:"nickName"`)
		assert.Contains(t, model, `json:"loginCount"`)
		assert.Contains(t, model, "column:deleted_at")
		// the gorm tags carry the column types
		assert.Contains(t, model, "type:character varying(64)")
		assert.Contains(t, model, "type:numeric(14,4)")
		assert.Contains(t, model, `"github.com/shopspring/decimal"`)

		// gorm gen leaves the import of the model package out when go list cannot
		// find it, the generation adds it with the module path of the context.
		for _, table := range []string{userTable, logTable} {
			query := readFile(t, filepath.Join(dir, "query", table+".gen.go"))
			assert.Contains(t, query, "\t\""+modulePath+"/model\"\n", table)
			assert.NotContains(t, query, "\n\t\"model\"\n", table)
		}
		assert.Contains(t, out.String(), "(0 corrected, 2 added)")
	})

	t.Run("regeneration with a prune", func(t *testing.T) {
		var out bytes.Buffer
		result, err := Generate(&Context{
			Dir:        dir,
			ModulePath: modulePath,
			Source:     Source{URL: dsn},
			Tables:     []string{userTable + ".*"},
			Exclude:    []string{".*_log$"},
			Prune:      true,
			Out:        &out,
		})

		require.NoError(t, err, out.String())
		assert.Equal(t, []string{userTable}, result.Tables)
		// the files of the dropped table go, in the query package and in the model package
		assert.ElementsMatch(t, []string{
			filepath.Join(dir, "query", logTable+".gen.go"),
			filepath.Join(dir, "model", logTable+".gen.go"),
		}, result.Pruned)
		assert.NoFileExists(t, filepath.Join(dir, "query", logTable+".gen.go"))
		assert.NoFileExists(t, filepath.Join(dir, "model", logTable+".gen.go"))
		assertFileExists(t, filepath.Join(dir, "query", userTable+".gen.go"))
		assertFileExists(t, filepath.Join(dir, "model", userTable+".gen.go"))
		// the entry file of the query package is never pruned
		assertFileExists(t, filepath.Join(dir, "query", "gen.go"))
	})

	t.Run("no table matches", func(t *testing.T) {
		_, err := Generate(&Context{
			Dir:        dir,
			ModulePath: modulePath,
			Source:     Source{URL: dsn},
			Tables:     []string{"no_such_table"},
		})

		assert.ErrorContains(t, err, "no table matches")
	})

	t.Run("the generated code compiles", func(t *testing.T) {
		// The go.mod is written by the test, never by the tool: the generated
		// code is built the way a user would build it. golang.org/x/tools is
		// required explicitly, the old version gorm.io/gen asks for does not
		// build with a recent Go, a go get of it is what a user has to do too.
		goMod := "module " + modulePath + "\n\ngo 1.25\n\nrequire (\n" +
			"\tgorm.io/gorm v1.31.2\n\tgorm.io/gen v0.3.29\n\tgorm.io/plugin/dbresolver v1.6.2\n" +
			"\tgithub.com/shopspring/decimal v1.4.0\n\tgolang.org/x/tools v0.48.0\n)\n"
		write(t, dir, "go.mod", goMod)

		// the dependencies are resolved by go itself, a missing go.sum entry is added
		cmd := exec.Command("go", "build", "-mod=mod", "./...")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off")
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, string(output))
	})
}

func assertFileExists(t *testing.T, path string) {
	t.Helper()

	if _, err := os.Stat(path); err != nil {
		t.Errorf("%s does not exist: %v", path, err)
	}
}
