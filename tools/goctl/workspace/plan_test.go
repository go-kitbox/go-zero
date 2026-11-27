package workspace

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuildPlanReportsAllProblems(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "doc/b.api", "service b-api {\n\t@handler PingHandler\n\tget /ping\n}\n")
	writeFile(t, root, "doc/b.proto", protoContent)

	cfg := parse(t, `generate:
  api:
    - name: broken
      apis: []
    - name: b
      module: example.com/b
      dir_api: api/b-app
      apis:
        - dir: main
        - idl: doc/missing.api
        - idl: doc/missing.api
          dir: main
        - idl: doc/b.api
          dir: styled
          style: nonsense
        - idl: doc/b.api
          dir: main
        - idl: doc/b.api
          dir: main
        - idl: doc/b.api
          dir: ../outside
        - idl: doc/b.api
          dir: other
          module: has space
  rpc:
    - name: r
      module: example.com/r
      dir_rpc: svc/r
      dir_lib: lib/r
      protos: []
    - name: s
      module: example.com/s
      dir_rpc: svc/s
      protos:
        - idl: doc/b.proto
          client_only: true
          client: false
        - idl: doc/b.proto
          dir: p
          proto_path: [doc/nowhere]
        - idl: doc/b.proto
          dir: q
`)

	_, errs := BuildPlan(filepath.Join(root, ConfigFileName), cfg, Options{Only: []string{"api", "nope"}})

	// every problem is reported, with the place it comes from, in the order of the config.
	var messages []string
	for _, err := range errs {
		messages = append(messages, err.Error())
	}
	assert.Equal(t, []string{
		`--only: unknown category "nope", expected one of model, rpc, api`,

		"api.broken: missing module",
		"api.broken: missing dir_api",
		"api.broken: missing apis",

		"api.b.apis[0]: missing idl",
		"api.b.apis[1]: missing dir",
		`api.b.apis[2]: idl "doc/missing.api": stat ` +
			filepath.Join(root, "doc", "missing.api") + `: no such file or directory`,
		`api.b.apis[3]: invalid style "nonsense"`,
		`api.b.apis[5]: dir "main" is already used by apis[4]`,
		// a directory escaping the module directory cannot be given a package name.
		"api.b.apis[6]: the work directory " + filepath.Join(root, "api", "outside") +
			" is not inside the module directory " + filepath.Join(root, "api", "b-app"),
		`api.b.apis[7]: invalid module "has space"`,

		"rpc.r: missing protos",
		"rpc.r: missing module_lib, it is required by dir_lib",

		"rpc.s.protos[0]: missing dir",
		"rpc.s.protos[0]: client_only cannot be combined with client: false",
		`rpc.s.protos[1]: proto_path "doc/nowhere" is not a directory`,
	}, messages)
}

func TestBuildPlanSteps(t *testing.T) {
	root := newProject(t, projectConfig)

	plan, errs := BuildPlan(filepath.Join(root, ConfigFileName), parse(t, projectConfig), Options{})

	if !assert.Empty(t, errs) {
		return
	}

	type step struct{ category, group, title, entry string }
	var got []step
	var commands []string
	for _, s := range plan.Steps {
		got = append(got, step{s.Category, s.Group, s.Title, s.Entry})
		commands = append(commands, s.Command)
		if !assert.NotNil(t, s.Run) {
			return
		}
	}

	// model, then rpc, then api; inside a category the order of the config.
	assert.Equal(t, []step{
		{"rpc", "rpc.main", "server", "doc/greet.proto"},
		{"rpc", "rpc.main", "lib", "doc/greet.proto"},
		{"rpc", "rpc.main", "server", "doc/greet2.proto"},
		{"rpc", "rpc.main", "lib", "doc/greet2.proto"},
		{"api", "api.main", "go", "doc/main.api"},
		{"api", "api.main", "swagger", "doc/main.api"},
		{"api", "api.main", "ts", "doc/main.api"},
		{"api", "api.main", "js", "doc/main.api"},
		{"api", "api.main", "go", "doc/greet.api"},
		{"api", "api.main", "swagger", "doc/greet.api"},
	}, got)

	// the equivalent command lines are relative to the config file.
	assert.Equal(t, []string{
		"goctl rpc protoc doc/greet.proto --client=false --go_out=lib/lib-common/greet --go-grpc_out=lib/lib-common/greet --zrpc_out=svc/svc-main-rpc/greet",
		"goctl rpc protoc doc/greet.proto --client-only --go_out=lib/lib-common/greet --go-grpc_out=lib/lib-common/greet --zrpc_out=lib/lib-common/greet",
		"goctl rpc protoc doc/greet2.proto --client=false --go_out=lib/lib-common/greet2 --go-grpc_out=lib/lib-common/greet2 --zrpc_out=svc/svc-main-rpc/greet2",
		"goctl rpc protoc doc/greet2.proto --client-only --go_out=lib/lib-common/greet2 --go-grpc_out=lib/lib-common/greet2 --zrpc_out=lib/lib-common/greet2",
		"goctl api go -api doc/main.api -dir api/api-app/main -style gozero",
		"goctl api swagger -api doc/main.api -dir doc/swagger -filename main",
		"goctl api ts -api doc/main.api -dir app/h5-app/ts/main",
		"goctl api js -api doc/main.api -dir app/h5-admin/js/main",
		"goctl api go -api doc/greet.api -dir api/api-app/greet -style gozero",
		"goctl api swagger -api doc/greet.api -dir doc/swagger",
	}, commands)

	assert.Equal(t, root, filepath.Clean(plan.Output))
	assert.Empty(t, plan.DirTpl)
	// each module root directory with its package name.
	assert.Equal(t, map[string]string{
		filepath.Join(root, "svc", "svc-main-rpc"): "example.com/svc/main",
		filepath.Join(root, "lib", "lib-common"):   "example.com/lib/common",
		filepath.Join(root, "api", "api-app"):      "example.com/api-main",
	}, plan.Modules)
}

func TestBuildPlanOutputAndAbsoluteDirs(t *testing.T) {
	swaggerDir := filepath.Join(t.TempDir(), "swagger")
	root := newProject(t, `generate:
  output: build/out
  api:
    - name: main
      module: example.com/api-main
      dir_api: api/api-app
      apis:
        - idl: doc/main.api
          dir: main
          swagger_dir: `+swaggerDir+`
`)

	plan, errs := BuildPlan(filepath.Join(root, ConfigFileName),
		parse(t, readFile(t, filepath.Join(root, ConfigFileName))), Options{})

	if !assert.Empty(t, errs) {
		return
	}
	// output is relative to the config file, an absolute directory is used as it is.
	assert.Equal(t, filepath.Join(root, "build", "out"), plan.Output)
	assert.Equal(t, map[string]string{
		filepath.Join(root, "build", "out", "api", "api-app"): "example.com/api-main",
	}, plan.Modules)
	if assert.Len(t, plan.Steps, 2) {
		assert.Contains(t, plan.Steps[0].Command, "-dir build/out/api/api-app/main ")
		assert.Contains(t, plan.Steps[1].Command, "-dir "+filepath.ToSlash(swaggerDir))
	}
}

func TestBuildPlanDirTpl(t *testing.T) {
	root := newProject(t, `generate:
  dir_tpl: tpl
  api:
    - name: main
      module: example.com/api-main
      dir_api: api/api-app
      apis:
        - idl: doc/main.api
          dir: main
`)
	requireMkdir(t, filepath.Join(root, "tpl"))

	plan, errs := BuildPlan(filepath.Join(root, ConfigFileName),
		parse(t, readFile(t, filepath.Join(root, ConfigFileName))), Options{})

	if !assert.Empty(t, errs) {
		return
	}
	assert.Equal(t, filepath.Join(root, "tpl"), plan.DirTpl)
}

func TestBuildPlanMissingDirTpl(t *testing.T) {
	root := newProject(t, "generate:\n  dir_tpl: nowhere\n")

	_, errs := BuildPlan(filepath.Join(root, ConfigFileName),
		parse(t, readFile(t, filepath.Join(root, ConfigFileName))), Options{})

	if assert.Len(t, errs, 1) {
		assert.Contains(t, errs[0].Error(), "generate.dir_tpl: nowhere is not a directory")
	}
}

func TestBuildPlanRpcWithoutLib(t *testing.T) {
	root := newProject(t, `generate:
  rpc:
    - name: plain
      module: example.com/plain
      dir_rpc: svc/plain
      protos:
        - idl: doc/greet.proto
          dir: greet
        - idl: doc/greet.proto
          dir: client-only
          client_only: true
        - idl: doc/greet.proto
          dir: no-client
          client: false
          style: go_zero
          multiple: true
          proto_path: [doc]
`)

	plan, errs := BuildPlan(filepath.Join(root, ConfigFileName),
		parse(t, readFile(t, filepath.Join(root, ConfigFileName))), Options{})

	if !assert.Empty(t, errs) {
		return
	}
	var commands []string
	for _, step := range plan.Steps {
		commands = append(commands, step.Command)
	}
	// without dir_lib everything goes into one directory, like the command line does by default.
	// client defaults to true, so client_only alone is valid.
	assert.Equal(t, []string{
		"goctl rpc protoc doc/greet.proto --go_out=svc/plain/greet --go-grpc_out=svc/plain/greet --zrpc_out=svc/plain/greet",
		"goctl rpc protoc doc/greet.proto --go_out=svc/plain/client-only --go-grpc_out=svc/plain/client-only --zrpc_out=svc/plain/client-only --client-only",
		"goctl rpc protoc doc/greet.proto --go_out=svc/plain/no-client --go-grpc_out=svc/plain/no-client --zrpc_out=svc/plain/no-client -I doc -multiple --client=false",
	}, commands)
	assert.Equal(t, map[string]string{
		filepath.Join(root, "svc", "plain"): "example.com/plain",
	}, plan.Modules)
}

func TestBuildPlanEntryModules(t *testing.T) {
	// an entry may be a module of its own, overriding the package names of its group.
	root := newProject(t, `generate:
  api:
    - name: main
      module: example.com/api-main
      dir_api: api/api-app
      apis:
        - idl: doc/main.api
          dir: main
        - idl: doc/greet.api
          dir: greet
          module: example.com/greet
  rpc:
    - name: main
      module: example.com/svc/main
      dir_rpc: svc/svc-main-rpc
      module_lib: example.com/lib/common
      dir_lib: lib/lib-common
      protos:
        - idl: doc/greet.proto
          dir: vip
          module: example.com/vip-rpc
          module_lib: example.com/vip-lib
`)

	plan, errs := BuildPlan(filepath.Join(root, ConfigFileName),
		parse(t, readFile(t, filepath.Join(root, ConfigFileName))), Options{})

	if !assert.Empty(t, errs) {
		return
	}
	assert.Equal(t, map[string]string{
		filepath.Join(root, "api", "api-app"):             "example.com/api-main",
		filepath.Join(root, "api", "api-app", "greet"):    "example.com/greet",
		filepath.Join(root, "svc", "svc-main-rpc"):        "example.com/svc/main",
		filepath.Join(root, "svc", "svc-main-rpc", "vip"): "example.com/vip-rpc",
		filepath.Join(root, "lib", "lib-common"):          "example.com/lib/common",
		filepath.Join(root, "lib", "lib-common", "vip"):   "example.com/vip-lib",
	}, plan.Modules)
}

func TestBuildPlanSameDirForTwoModules(t *testing.T) {
	root := newProject(t, `generate:
  api:
    - name: a
      module: example.com/a
      dir_api: shared
      apis:
        - idl: doc/main.api
          dir: main
    - name: b
      module: example.com/b
      dir_api: shared
      apis:
        - idl: doc/main.api
          dir: main
`)

	_, errs := BuildPlan(filepath.Join(root, ConfigFileName),
		parse(t, readFile(t, filepath.Join(root, ConfigFileName))), Options{})

	if assert.Len(t, errs, 1) {
		assert.Contains(t, errs[0].Error(), "is the root directory of both example.com/a and example.com/b")
	}
}
