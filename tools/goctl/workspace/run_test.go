package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	mainAPIContent = `type LoginReq {
	Username string ` + "`json:\"username\"`" + `
	Password string ` + "`json:\"password\"`" + `
}

type LoginResp {
	Token string ` + "`json:\"token\"`" + `
}

service main-api {
	@handler LoginHandler
	post /login (LoginReq) returns (LoginResp)
}
`
	greetAPIContent = `type GreetReq {
	Name string ` + "`path:\"name\"`" + `
}

service greet-api {
	@handler GreetHandler
	get /greet/from/:name (GreetReq)
}
`
	protoContent = `syntax = "proto3";

package greet;

option go_package = "./greet";

message Req { string name = 1; }
message Resp { string message = 1; }

service Greeter {
  rpc Greet(Req) returns (Resp);
}
`
	farewellProtoContent = `syntax = "proto3";

package farewell;

option go_package = "./farewell";

message Req { string name = 1; }
message Resp { string message = 1; }

service Fareweller {
  rpc Bye(Req) returns (Resp);
}
`

	// projectConfig mirrors the layout of a project with an api module,
	// an rpc module and a lib module holding the pb and client code.
	projectConfig = `generate:
  output: .
  style: gozero

  api:
    - name: main
      module: example.com/api-main
      dir_api: api/api-app
      apis:
        - idl: doc/main.api
          dir: main
          swagger_dir: doc/swagger
          swagger_filename: main
          ts_dir: app/h5-app/ts/main
          js_dir: app/h5-admin/js/main
        - idl: doc/greet.api
          dir: greet
          swagger_dir: doc/swagger

  rpc:
    - name: main
      module: example.com/svc/main
      dir_rpc: svc/svc-main-rpc
      module_lib: example.com/lib/common
      dir_lib: lib/lib-common
      protos:
        - idl: doc/greet.proto
          dir: greet
        - idl: doc/greet2.proto
          dir: greet2
`
)

// requireProtoc skips the test when the rpc toolchain is not installed.
func requireProtoc(t *testing.T) {
	t.Helper()

	for _, name := range []string{"protoc", "protoc-gen-go", "protoc-gen-go-grpc"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("%s is required for RPC generation: %v", name, err)
		}
	}
}

func writeFile(t *testing.T, root, name, content string) {
	t.Helper()

	path := filepath.Join(root, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func readFile(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}

func parse(t *testing.T, content string) *Config {
	t.Helper()

	path := filepath.Join(t.TempDir(), ConfigFileName)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	cfg, err := LoadConfig(path)
	require.NoError(t, err)
	return cfg
}

// newProject writes the idl files and the config of a project into a fresh directory.
func newProject(t *testing.T, config string) string {
	t.Helper()

	root := t.TempDir()
	writeFile(t, root, "doc/main.api", mainAPIContent)
	writeFile(t, root, "doc/greet.api", greetAPIContent)
	writeFile(t, root, "doc/greet.proto", protoContent)
	writeFile(t, root, "doc/greet2.proto", farewellProtoContent)
	writeFile(t, root, ConfigFileName, config)
	return root
}

func runConfig(t *testing.T, configPath string, opts Options) error {
	t.Helper()

	return Run([]string{configPath}, opts)
}

func TestRun(t *testing.T) {
	requireProtoc(t)

	t.Run("everything is generated from the config", func(t *testing.T) {
		root := newProject(t, projectConfig)
		t.Chdir(root)

		require.NoError(t, Run(nil, Options{}))

		assertProject(t, root)
	})

	t.Run("the config path may point anywhere", func(t *testing.T) {
		root := newProject(t, projectConfig)
		// the working directory is not the one of the config file.
		t.Chdir(t.TempDir())

		require.NoError(t, runConfig(t, filepath.Join(root, ConfigFileName), Options{}))

		assertProject(t, root)
	})

	t.Run("dry-run generates nothing", func(t *testing.T) {
		root := newProject(t, projectConfig)

		require.NoError(t, runConfig(t, filepath.Join(root, ConfigFileName), Options{DryRun: true}))

		entries, err := os.ReadDir(root)
		if assert.NoError(t, err) {
			var names []string
			for _, e := range entries {
				names = append(names, e.Name())
			}
			assert.ElementsMatch(t, []string{"doc", ConfigFileName}, names)
		}
	})

	t.Run("running again keeps hand-written code", func(t *testing.T) {
		root := newProject(t, projectConfig)
		configPath := filepath.Join(root, ConfigFileName)
		require.NoError(t, runConfig(t, configPath, Options{}))

		const marker = "// my business code\n"
		// The server file of an rpc service is regenerated on every run, like
		// goctl rpc protoc does, so that new rpc methods get their server method.
		handWritten := []string{
			"svc/svc-main-rpc/greet/internal/logic/greetlogic.go",
			"svc/svc-main-rpc/greet/internal/svc/servicecontext.go",
			"svc/svc-main-rpc/greet/etc/greet.yaml",
			"api/api-app/main/internal/logic/loginlogic.go",
			"api/api-app/main/internal/svc/servicecontext.go",
			"api/api-app/main/etc/main-api.yaml",
		}
		for _, name := range handWritten {
			path := filepath.Join(root, filepath.FromSlash(name))
			require.NoError(t, os.WriteFile(path, append(readFileBytes(t, path), marker...), 0o644))
		}

		require.NoError(t, runConfig(t, configPath, Options{}))

		for _, name := range handWritten {
			assert.True(t, strings.HasSuffix(readFile(t, filepath.Join(root, filepath.FromSlash(name))), marker),
				"%s was overwritten", name)
		}
		// and the generated files are still complete.
		assertProject(t, root)
	})

	t.Run("the module line of go.mod follows the config", func(t *testing.T) {
		root := newProject(t, projectConfig)
		goModPath := filepath.Join(root, "api", "api-app", "go.mod")
		require.NoError(t, os.MkdirAll(filepath.Dir(goModPath), 0o755))
		require.NoError(t, os.WriteFile(goModPath,
			[]byte("module old.example.com/api\n\ngo 1.25 // keep\n"), 0o644))

		require.NoError(t, runConfig(t, filepath.Join(root, ConfigFileName), Options{}))

		assert.Equal(t, "module example.com/api-main\n\ngo 1.25 // keep\n", readFile(t, goModPath))
		// go.mod is never created.
		assertNoGoModBesides(t, root, goModPath)
	})

	t.Run("an unreadable go.mod stops the run before generating", func(t *testing.T) {
		root := newProject(t, projectConfig)
		writeFile(t, root, "lib/lib-common/go.mod", "// no module line here\n")

		err := runConfig(t, filepath.Join(root, ConfigFileName), Options{})

		assert.ErrorContains(t, err, "has no module line")
		assert.NoDirExists(t, filepath.Join(root, "svc"))
		assert.NoDirExists(t, filepath.Join(root, "api"))
	})

	t.Run("only the selected categories", func(t *testing.T) {
		root := newProject(t, projectConfig)

		require.NoError(t, runConfig(t, filepath.Join(root, ConfigFileName), Options{Only: []string{CategoryAPI}}))

		assert.DirExists(t, filepath.Join(root, "api"))
		assert.NoDirExists(t, filepath.Join(root, "svc"))
		assert.NoDirExists(t, filepath.Join(root, "lib"))
	})

	t.Run("a failing step stops the run", func(t *testing.T) {
		root := newProject(t, projectConfig)
		// the second api file is broken, the steps after it must not run.
		writeFile(t, root, "doc/greet.api", "this is not an api file\n")
		writeFile(t, root, "doc/never.api", "service never-api {\n\t@handler NeverHandler\n\tget /never\n}\n")

		err := runConfig(t, filepath.Join(root, ConfigFileName), Options{})

		if assert.Error(t, err) {
			// the location of the failing step is part of the message.
			assert.Contains(t, err.Error(), "api.main go (doc/greet.api)")
		}
		// rpc runs before api, so it is complete. The steps of the first api file
		// ran too, the ones of the broken file and after did not.
		assert.DirExists(t, filepath.Join(root, "svc", "svc-main-rpc", "greet"))
		assert.FileExists(t, filepath.Join(root, "doc", "swagger", "main.json"))
		assert.NoFileExists(t, filepath.Join(root, "doc", "swagger", "greet.json"))
	})
}

// assertProject checks the files generated for projectConfig and, above all,
// that every import path follows the package names of the config.
func assertProject(t *testing.T, root string) {
	t.Helper()

	for _, name := range []string{
		"api/api-app/main/main.go",
		"api/api-app/main/internal/handler/routes.go",
		"api/api-app/main/internal/logic/loginlogic.go",
		"api/api-app/greet/greet.go",
		"doc/swagger/main.json",
		"doc/swagger/greet.json",
		"app/h5-app/ts/main/main.ts",
		"app/h5-app/ts/main/gocliRequest.ts",
		"app/h5-admin/js/main/main.js",
		"app/h5-admin/js/main/mainComponents.js",
		"app/h5-admin/js/main/gocliRequest.js",
		"lib/lib-common/greet/greet/greet.pb.go",
		"lib/lib-common/greet/greet/greet_grpc.pb.go",
		"lib/lib-common/greet/greeter/greeter.go",
		"lib/lib-common/greet2/farewell/greet2.pb.go",
		"lib/lib-common/greet2/fareweller/fareweller.go",
		"svc/svc-main-rpc/greet/greet.go",
		"svc/svc-main-rpc/greet/etc/greet.yaml",
		"svc/svc-main-rpc/greet/internal/config/config.go",
		"svc/svc-main-rpc/greet/internal/logic/greetlogic.go",
		"svc/svc-main-rpc/greet/internal/server/greeterserver.go",
		"svc/svc-main-rpc/greet/internal/svc/servicecontext.go",
		"svc/svc-main-rpc/greet2/farewell.go",
		"svc/svc-main-rpc/greet2/internal/logic/byelogic.go",
	} {
		assert.FileExists(t, filepath.Join(root, filepath.FromSlash(name)))
	}

	content := func(name string) string {
		return readFile(t, filepath.Join(root, filepath.FromSlash(name)))
	}
	const (
		pbPackage    = `"example.com/lib/common/greet/greet"`
		serverPkg    = `"example.com/svc/main/greet/`
		apiPackage   = `"example.com/api-main/`
		libClientDir = "lib/lib-common/greet/"
	)

	// the server skeleton belongs to the rpc module and refers to the pb code
	// by the package name of the lib module.
	assert.Contains(t, content("svc/svc-main-rpc/greet/greet.go"), pbPackage)
	assert.Contains(t, content("svc/svc-main-rpc/greet/greet.go"), serverPkg+"internal/server\"")
	assert.Contains(t, content("svc/svc-main-rpc/greet/greet.go"), serverPkg+"internal/svc\"")
	assert.Contains(t, content("svc/svc-main-rpc/greet/internal/server/greeterserver.go"), pbPackage)
	assert.Contains(t, content("svc/svc-main-rpc/greet/internal/logic/greetlogic.go"), pbPackage)
	assert.Contains(t, content("svc/svc-main-rpc/greet/internal/logic/greetlogic.go"), serverPkg+"internal/svc\"")
	assert.Contains(t, content("svc/svc-main-rpc/greet/internal/svc/servicecontext.go"), serverPkg+"internal/config\"")
	assert.Contains(t, content("svc/svc-main-rpc/greet/internal/server/greeterserver.go"), serverPkg+"internal/logic\"")

	// the pb and client code belongs to the lib module.
	assert.Contains(t, content(libClientDir+"greeter/greeter.go"), pbPackage)
	for _, name := range []string{"lib/lib-common/greet/greeter/greeter.go", "lib/lib-common/greet2/fareweller/fareweller.go"} {
		assert.NotContains(t, content(name), "example.com/svc", "%s must not refer to the rpc module", name)
	}
	// the server skeleton has no client, it lives in the lib module.
	assert.NoDirExists(t, filepath.Join(root, "svc", "svc-main-rpc", "greet", "greeter"))

	// the api services belong to the api module.
	assert.Contains(t, content("api/api-app/main/main.go"), apiPackage+"main/internal/handler\"")
	assert.Contains(t, content("api/api-app/main/main.go"), apiPackage+"main/internal/svc\"")
	assert.Contains(t, content("api/api-app/main/internal/logic/loginlogic.go"), apiPackage+"main/internal/types\"")
	assert.Contains(t, content("api/api-app/greet/greet.go"), `"example.com/api-main/greet/internal/handler"`)

	assertNoGoMod(t, root)
	assertNoPathInGoFiles(t, root, root)
}

func readFileBytes(t *testing.T, path string) []byte {
	t.Helper()

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return content
}

func requireMkdir(t *testing.T, dir string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(dir, 0o755))
}

func assertNoGoMod(t *testing.T, root string) {
	t.Helper()

	assertNoGoModBesides(t, root, "")
}

// assertNoGoModBesides fails when a go.mod is found under root, except excepted.
func assertNoGoModBesides(t *testing.T, root, excepted string) {
	t.Helper()

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == "go.mod" && path != excepted {
			t.Errorf("go.mod must not be created, found %s", path)
		}
		return nil
	})
	assert.NoError(t, err)
}

// assertNoPathInGoFiles fails when a Go file embeds the given directory path,
// which is what happens when an import path is computed from a directory
// outside of the module.
func assertNoPathInGoFiles(t *testing.T, root, path string) {
	t.Helper()

	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") {
			return nil
		}
		if strings.Contains(string(readFileBytes(t, p)), path) {
			t.Errorf("%s refers to the directory %s", p, path)
		}
		return nil
	})
	assert.NoError(t, err)
}
