package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestBuildPlanModel(t *testing.T) {
	t.Setenv("WORKSPACE_TEST_PG_PASSWORD", "secret")

	root := newProject(t, `generate:
  model:
    - name: main
      module: example.com/lib/common
      dir: lib/lib-common
      datasource:
        host: 127.0.0.1
        port: 5432
        user: pulsar
        password: ${WORKSPACE_TEST_PG_PASSWORD}
        dbname: gc_v4
        schema: public
      tables: ['user_.*', 'order_.*']
      exclude: '.*_log$'
      prune: true
    - name: legacy
      module: example.com/lib/wallet
      dir: lib/lib-wallet
      model_pkg: wallet_model
      datasource:
        url: postgres://user:s3cret@localhost:5433/wallet
`)

	plan, errs := BuildPlan(filepath.Join(root, ConfigFileName),
		parse(t, readFile(t, filepath.Join(root, ConfigFileName))), Options{})

	if !assert.Empty(t, errs) {
		return
	}

	require.Len(t, plan.Steps, 2)
	assert.Equal(t, CategoryModel, plan.Steps[0].Category)
	assert.Equal(t, CategoryModel, plan.Steps[1].Category)
	// the database tells the steps apart in messages
	assert.Equal(t, "model.main", plan.Steps[0].Group)
	assert.Equal(t, "gc_v4", plan.Steps[0].Entry)
	assert.Equal(t, "model.legacy", plan.Steps[1].Group)
	assert.Equal(t, "localhost:5433/wallet", plan.Steps[1].Entry)

	var commands []string
	for _, step := range plan.Steps {
		commands = append(commands, step.Command)
	}
	assert.Equal(t, []string{
		"gorm-gen tables=[user_.*, order_.*] exclude=[.*_log$] -> lib/lib-common (model, query)",
		"gorm-gen tables=[] exclude=[] -> lib/lib-wallet (wallet_model, query)",
	}, commands)

	// what is shown and reported never contains the credentials of the database
	for _, step := range plan.Steps {
		for _, text := range []string{step.Entry, step.Group, step.Command} {
			assert.NotContains(t, text, "s3cret")
			assert.NotContains(t, text, "secret")
		}
	}

	// the package name of the model directory is taken from the config
	assert.Equal(t, map[string]string{
		filepath.Join(root, "lib", "lib-common"): "example.com/lib/common",
		filepath.Join(root, "lib", "lib-wallet"): "example.com/lib/wallet",
	}, plan.Modules)
}

func TestBuildPlanModelProblems(t *testing.T) {
	root := newProject(t, `generate:
  model:
    - name: broken
    - name: same
      module: example.com/m
      dir: lib/same
      model_pkg: x
      query_pkg: x
      datasource:
        url: postgres://localhost/db
    - name: no-user
      module: example.com/m
      dir: lib/no-user
      datasource:
        host: h
        dbname: d
    - name: bad-pattern
      module: example.com/m
      dir: lib/bad-pattern
      datasource:
        url: postgres://localhost/db
      tables: ['a(']
    - name: no-password
      module: example.com/m
      dir: lib/no-password
      datasource:
        user: u
        dbname: d
        password: ${WORKSPACE_TEST_PG_NOT_SET}
`)

	_, errs := BuildPlan(filepath.Join(root, ConfigFileName),
		parse(t, readFile(t, filepath.Join(root, ConfigFileName))), Options{})

	var messages []string
	for _, err := range errs {
		messages = append(messages, err.Error())
	}
	if assert.Len(t, messages, 7) {
		assert.Equal(t, []string{
			"model.broken: missing module",
			"model.broken: missing dir",
			"model.broken: missing datasource",
			"model.same: model_pkg and query_pkg cannot have the same name",
			"model.no-user: datasource: the database user is required when the connection string is not set",
		}, messages[:5])
		// the reason of the regular expression engine is part of the message
		assert.Contains(t, messages[5], `model.bad-pattern: tables: invalid regular expression "a(": error parsing regexp`)
		assert.Equal(t, messages[6], `model.no-password: datasource: the environment variable WORKSPACE_TEST_PG_NOT_SET referenced by "${WORKSPACE_TEST_PG_NOT_SET}" is not set`)
	}
}

// TestRunModel generates the GORM code of real tables through goctl workspace.
// It needs a PostgreSQL, so it only runs when GOCTL_TEST_PG_DSN is set.
func TestRunModel(t *testing.T) {
	dsn := os.Getenv("GOCTL_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("set GOCTL_TEST_PG_DSN to a PostgreSQL connection string to run this test")
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`CREATE TABLE ws_user (id bigserial PRIMARY KEY, name varchar(32) NOT NULL)`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE ws_user_log (id bigserial PRIMARY KEY)`).Error)
	t.Cleanup(func() {
		_ = db.Exec(`DROP TABLE IF EXISTS ws_user_log`).Error
		_ = db.Exec(`DROP TABLE IF EXISTS ws_user`).Error
	})

	const module = "git.bwdevops.com/cg-platform-v4/lib/common"
	config := `generate:
  model:
    - name: common
      module: ` + module + `
      dir: lib/lib-common
      datasource:
        url: '` + dsn + `'
      tables: ['ws_user', 'ws_user_.*']
      exclude: ['.*_log$']
  api:
    - name: main
      module: example.com/api-main
      dir_api: api/api-app
      apis:
        - idl: doc/main.api
          dir: main
`
	libDir := func(root string) string { return filepath.Join(root, "lib", "lib-common") }

	t.Run("dry-run does not connect and generates nothing", func(t *testing.T) {
		root := newProject(t, config)

		require.NoError(t, runConfig(t, filepath.Join(root, ConfigFileName), Options{DryRun: true}))

		assert.NoDirExists(t, libDir(root))
		assert.NoDirExists(t, filepath.Join(root, "api"))
	})

	t.Run("model runs before api", func(t *testing.T) {
		root := newProject(t, config)

		require.NoError(t, runConfig(t, filepath.Join(root, ConfigFileName), Options{}))

		assertGeneratedModel(t, libDir(root), module)
		assert.DirExists(t, filepath.Join(root, "api", "api-app", "main"))
		assertNoGoMod(t, root)
	})

	t.Run("only model", func(t *testing.T) {
		root := newProject(t, config)

		require.NoError(t, runConfig(t, filepath.Join(root, ConfigFileName), Options{Only: []string{CategoryModel}}))

		assertGeneratedModel(t, libDir(root), module)
		assert.NoDirExists(t, filepath.Join(root, "api"))
	})
}

func assertGeneratedModel(t *testing.T, libDir, module string) {
	t.Helper()

	assert.FileExists(t, filepath.Join(libDir, "model", "ws_user.gen.go"))
	assert.FileExists(t, filepath.Join(libDir, "query", "gen.go"))
	assert.FileExists(t, filepath.Join(libDir, "query", "ws_user.gen.go"))
	// the excluded table is not generated
	assert.NoFileExists(t, filepath.Join(libDir, "model", "ws_user_log.gen.go"))

	query := readFile(t, filepath.Join(libDir, "query", "ws_user.gen.go"))
	assert.Contains(t, query, "\t\""+module+"/model\"\n")
}
