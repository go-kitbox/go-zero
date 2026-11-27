package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

const sampleConfig = `# the existing section, it belongs to goctl model
model:
  types_map:
    bigint:
      type: int64

generate:
  output: .
  style: gozero
  dir_tpl: template1

  api:
    - name: main
      module: github.com/myorg/api-main
      dir_api: api/api-app
      apis:
        - idl: doc/main.api
          dir: main
          swagger_dir: doc/swagger_main
          swagger_filename: main
          swagger_yaml: true
          dart_dir: app/dart/main
          dart_hostname: example.com
          dart_scheme: https
          dart_legacy: true
          ts_dir: app/ts/main
          ts_caller: webapi
          ts_unwrap: true
          js_dir: app/js/main
        - idl: doc/greet.api
          dir: greet
          module: github.com/myorg/greet
          style: go_zero
          test: true
          type_group: true

  rpc:
    - name: main
      module: github.com/myorg/svc-main
      dir_rpc: svc/svc-main-rpc
      module_lib: github.com/myorg/lib-common
      dir_lib: lib/lib-common
      protos:
        - idl: doc/greet.proto
          dir: greet
          proto_path: [doc, third_party]
          multiple: true
        - idl: doc/vip.proto
          dir: vip
          module: github.com/myorg/vip
          module_lib: github.com/myorg/vip-lib
          client_only: true
          style: goZero

  model:
    - name: main
      module: github.com/myorg/lib-common
      dir: lib/lib-common
      datasource:
        host: 127.0.0.1
        port: 5432
        user: pulsar
        password: ${WORKSPACE_TEST_PASSWORD}
        dbname: gc_v4
        schema: public
      tables: ['user_.*', 'order_.*']
      exclude: '.*_log$, .*_tmp$'
      prune: true
`

func writeConfig(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), ConfigFileName)
	assert.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}

func TestLoadConfig(t *testing.T) {
	t.Setenv("WORKSPACE_TEST_PASSWORD", "secret")

	cfg, err := LoadConfig(writeConfig(t, sampleConfig))

	if !assert.NoError(t, err) {
		return
	}

	g := cfg.Generate
	assert.Equal(t, ".", g.Output)
	assert.Equal(t, "gozero", g.Style)
	assert.Equal(t, "template1", g.DirTpl)
	// the other top-level sections are kept aside, not rejected.
	assert.Contains(t, cfg.Others, "model")

	if assert.Len(t, g.API, 1) {
		group := g.API[0]
		assert.Equal(t, "main", group.Name)
		assert.Equal(t, "github.com/myorg/api-main", group.Module)
		assert.Equal(t, "api/api-app", group.DirAPI)

		if assert.Len(t, group.APIs, 2) {
			first := group.APIs[0]
			assert.Equal(t, "doc/main.api", first.IDL)
			assert.Equal(t, "main", first.Dir)
			assert.Equal(t, "doc/swagger_main", first.SwaggerDir)
			assert.Equal(t, "main", first.SwaggerFilename)
			assert.True(t, first.SwaggerYAML)
			assert.Equal(t, "app/dart/main", first.DartDir)
			assert.Equal(t, "example.com", first.DartHostname)
			assert.Equal(t, "https", first.DartScheme)
			assert.True(t, first.DartLegacy)
			assert.Equal(t, "app/ts/main", first.TSDir)
			assert.Equal(t, "webapi", first.TSCaller)
			assert.True(t, first.TSUnwrap)
			assert.Equal(t, "app/js/main", first.JSDir)
			assert.False(t, first.Test)

			second := group.APIs[1]
			assert.Equal(t, "github.com/myorg/greet", second.Module)
			assert.Equal(t, "go_zero", second.Style)
			assert.True(t, second.Test)
			assert.True(t, second.TypeGroup)
			assert.Empty(t, second.SwaggerDir)
		}
	}

	if assert.Len(t, g.RPC, 1) {
		group := g.RPC[0]
		assert.Equal(t, "github.com/myorg/svc-main", group.Module)
		assert.Equal(t, "svc/svc-main-rpc", group.DirRPC)
		assert.Equal(t, "github.com/myorg/lib-common", group.ModuleLib)
		assert.Equal(t, "lib/lib-common", group.DirLib)

		if assert.Len(t, group.Protos, 2) {
			first := group.Protos[0]
			assert.Equal(t, "doc/greet.proto", first.IDL)
			assert.Equal(t, []string{"doc", "third_party"}, first.ProtoPath)
			assert.True(t, first.Multiple)
			assert.False(t, first.ClientOnly)

			second := group.Protos[1]
			assert.Equal(t, "github.com/myorg/vip", second.Module)
			assert.Equal(t, "github.com/myorg/vip-lib", second.ModuleLib)
			assert.True(t, second.ClientOnly)
			assert.Equal(t, "goZero", second.Style)
		}
	}

	if assert.Len(t, g.Model, 1) {
		model := g.Model[0]
		assert.Equal(t, "github.com/myorg/lib-common", model.Module)
		assert.Equal(t, "lib/lib-common", model.Dir)
		assert.Equal(t, []string{"user_.*", "order_.*"}, []string(model.Tables))
		assert.Equal(t, []string{".*_log$", ".*_tmp$"}, []string(model.Exclude))
		assert.True(t, model.Prune)

		if assert.NotNil(t, model.Source) {
			assert.Equal(t, "127.0.0.1", model.Source.Host)
			assert.Equal(t, "${WORKSPACE_TEST_PASSWORD}", model.Source.Password)
			assert.Equal(t, "gc_v4", model.Source.DBName)
			assert.Equal(t, "public", model.Source.Schema)
		}
	}
}

func TestLoadConfigUnknownKeyInsideGenerate(t *testing.T) {
	cfg := "generate:\n  output: .\n  api:\n    - name: main\n      dir-api: api/api-app\n"

	_, err := LoadConfig(writeConfig(t, cfg))

	if !assert.Error(t, err) {
		return
	}
	// the key and its line are reported, so that a typo is not ignored silently.
	assert.Contains(t, err.Error(), "dir-api")
	assert.Contains(t, err.Error(), "line 5")
	assert.Contains(t, err.Error(), ConfigFileName)
}

func TestLoadConfigUnknownTopLevelKeyIsIgnored(t *testing.T) {
	cfg := "unknown-tool:\n  foo: bar\ngenerate:\n  output: build\n"

	loaded, err := LoadConfig(writeConfig(t, cfg))

	if !assert.NoError(t, err) {
		return
	}
	assert.Equal(t, "build", loaded.Generate.Output)
	assert.Equal(t, "bar", loaded.Others["unknown-tool"].(map[any]any)["foo"])
}

func TestLoadConfigWithoutGenerate(t *testing.T) {
	_, err := LoadConfig(writeConfig(t, "model:\n  types_map: {}\n"))

	assert.ErrorContains(t, err, "missing the generate section")
}

func TestLoadConfigMissingFile(t *testing.T) {
	_, err := LoadConfig(filepath.Join(t.TempDir(), "missing.yaml"))

	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestPatternList(t *testing.T) {
	t.Run("comma separated string", func(t *testing.T) {
		cfg := "generate:\n  model:\n    - name: main\n      tables: 'a.*, b_.*'\n"

		loaded, err := LoadConfig(writeConfig(t, cfg))

		if assert.NoError(t, err) && assert.Len(t, loaded.Generate.Model, 1) {
			assert.Equal(t, PatternList{"a.*", "b_.*"}, loaded.Generate.Model[0].Tables)
		}
	})

	t.Run("list", func(t *testing.T) {
		cfg := "generate:\n  model:\n    - name: main\n      tables:\n        - a.*\n        - b_.*\n"

		loaded, err := LoadConfig(writeConfig(t, cfg))

		if assert.NoError(t, err) && assert.Len(t, loaded.Generate.Model, 1) {
			assert.Equal(t, PatternList{"a.*", "b_.*"}, loaded.Generate.Model[0].Tables)
		}
	})

	t.Run("wrong type", func(t *testing.T) {
		cfg := "generate:\n  model:\n    - name: main\n      tables: 3\n"

		_, err := LoadConfig(writeConfig(t, cfg))

		assert.Error(t, err)
	})
}

func TestExpandEnv(t *testing.T) {
	t.Setenv("WORKSPACE_TEST_HOST", "db.internal")

	t.Run("references are replaced", func(t *testing.T) {
		got, err := expandEnv("host=${WORKSPACE_TEST_HOST} port=$WORKSPACE_TEST_HOST")

		assert.NoError(t, err)
		assert.Equal(t, "host=db.internal port=db.internal", got)
	})

	t.Run("a lone $ is kept", func(t *testing.T) {
		got, err := expandEnv(".*_log$")

		assert.NoError(t, err)
		assert.Equal(t, ".*_log$", got)
	})

	t.Run("a variable that is not set is an error", func(t *testing.T) {
		_, err := expandEnv("password=${WORKSPACE_TEST_NOT_SET}")

		assert.ErrorContains(t, err, "WORKSPACE_TEST_NOT_SET")
	})

	t.Run("a variable set to an empty string is not an error", func(t *testing.T) {
		t.Setenv("WORKSPACE_TEST_EMPTY", "")

		got, err := expandEnv("password=$WORKSPACE_TEST_EMPTY")

		assert.NoError(t, err)
		assert.Equal(t, "password=", got)
	})
}

func TestDataSourceExpand(t *testing.T) {
	t.Setenv("WORKSPACE_TEST_PASSWORD", "secret")

	t.Run("url and password", func(t *testing.T) {
		source, err := DataSource{
			URL:      "postgres://user:${WORKSPACE_TEST_PASSWORD}@localhost/db",
			Password: "$WORKSPACE_TEST_PASSWORD",
		}.expand()

		if assert.NoError(t, err) {
			assert.Equal(t, "postgres://user:secret@localhost/db", source.URL)
			assert.Equal(t, "secret", source.Password)
		}
	})

	t.Run("other fields are not expanded", func(t *testing.T) {
		source, err := DataSource{Host: "${WORKSPACE_TEST_HOST}"}.expand()

		if assert.NoError(t, err) {
			assert.Equal(t, "${WORKSPACE_TEST_HOST}", source.Host)
		}
	})
}
