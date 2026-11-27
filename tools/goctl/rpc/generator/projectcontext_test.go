package generator

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/util/ctx"
)

func TestDirPackage(t *testing.T) {
	projectCtx := &ctx.ProjectContext{Path: "example.com/svc", Dir: "/svc"}

	t.Run("without pb module", func(t *testing.T) {
		assert.Equal(t, "example.com/svc/greet/etc", dirPackage("/svc/greet/etc", projectCtx, &ZRpcContext{}))
	})

	t.Run("dir under the pb module", func(t *testing.T) {
		c := &ZRpcContext{PbModulePath: "example.com/lib", PbModuleDir: "/lib"}

		assert.Equal(t, "example.com/lib/sample", dirPackage("/lib/sample", projectCtx, c))
	})

	t.Run("pb module dir itself", func(t *testing.T) {
		c := &ZRpcContext{PbModulePath: "example.com/lib", PbModuleDir: "/lib"}

		assert.Equal(t, "example.com/lib", dirPackage("/lib", projectCtx, c))
	})

	t.Run("dir outside the pb module", func(t *testing.T) {
		c := &ZRpcContext{PbModulePath: "example.com/lib", PbModuleDir: "/lib"}

		assert.Equal(t, "example.com/svc/greet/etc", dirPackage("/svc/greet/etc", projectCtx, c))
	})

	t.Run("dir sharing the pb module prefix only", func(t *testing.T) {
		c := &ZRpcContext{PbModulePath: "example.com/lib", PbModuleDir: "/lib"}

		assert.Equal(t, "example.com/svc/lib2", dirPackage("/svc/lib2", projectCtx, c))
	})
}

func TestUnderDir(t *testing.T) {
	t.Run("root itself", func(t *testing.T) {
		assert.True(t, underDir("/a/b", "/a/b"))
	})

	t.Run("inside", func(t *testing.T) {
		assert.True(t, underDir("/a/b/c/d", "/a/b"))
	})

	t.Run("outside", func(t *testing.T) {
		assert.False(t, underDir("/a/c", "/a/b"))
	})

	t.Run("same prefix only", func(t *testing.T) {
		assert.False(t, underDir("/a/bc", "/a/b"))
	})

	t.Run("empty", func(t *testing.T) {
		assert.False(t, underDir("", "/a"))
		assert.False(t, underDir("/a", ""))
	})
}

func TestGenerateRejectsPartialPbModule(t *testing.T) {
	root := t.TempDir()
	err := NewGenerator("gozero", false).Generate(&ZRpcContext{
		Output:         root,
		PbModulePath:   "example.com/lib",
		ProtocCmd:      "protoc",
		IsGooglePlugin: true,
		IsGenClient:    true,
	})

	assert.ErrorContains(t, err, "PbModulePath and PbModuleDir must be set together")
}

// TestGeneratePbInAnotherModule generates a server whose pb files live in
// another module. The import path of the pb package must follow the module
// of the pb files, and no go.mod may be created.
func TestGeneratePbInAnotherModule(t *testing.T) {
	for _, name := range []string{"protoc", "protoc-gen-go", "protoc-gen-go-grpc"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("%s is required for RPC generation: %v", name, err)
		}
	}

	const (
		svcModule = "example.com/svc"
		libModule = "example.com/lib"
	)
	root := t.TempDir()
	libDir := filepath.Join(root, "lib")
	svcDir := filepath.Join(root, "svc")
	// protoc cannot write into a directory that does not exist yet,
	// the command line creates the output directories before generating.
	require.NoError(t, os.MkdirAll(libDir, 0o755))
	source := filepath.Join(root, "service.proto")
	proto := `syntax = "proto3";

package sample;

option go_package = "./sample";

message Request { string name = 1; }
message Response { string message = 1; }

service Sample {
  rpc Greet(Request) returns (Response);
}
`
	require.NoError(t, os.WriteFile(source, []byte(proto), 0o644))
	protocCmd := fmt.Sprintf("protoc -I=%q %q --go_out=%q --go-grpc_out=%q",
		filepath.ToSlash(root), filepath.ToSlash(source),
		filepath.ToSlash(libDir), filepath.ToSlash(libDir))

	svcCtx, err := ctx.NewProjectContext(svcDir, svcDir, svcModule)
	require.NoError(t, err)
	libCtx, err := ctx.NewProjectContext(libDir, libDir, libModule)
	require.NoError(t, err)

	t.Run("server", func(t *testing.T) {
		zctx := &ZRpcContext{
			Src:            source,
			ProtocCmd:      protocCmd,
			GoOutput:       libDir,
			GrpcOutput:     libDir,
			Output:         svcDir,
			ProjectContext: svcCtx,
			PbModulePath:   libModule,
			PbModuleDir:    libDir,

			IsGooglePlugin: true,
			IsGenClient:    false,
		}

		require.NoError(t, NewGenerator("gozero", false).Generate(zctx))

		main, err := os.ReadFile(filepath.Join(svcDir, "sample.go"))
		if assert.NoError(t, err) {
			assert.Contains(t, string(main), `"`+libModule+`/sample"`)
			assert.Contains(t, string(main), `"`+svcModule+`/internal/server"`)
			assert.Contains(t, string(main), `"`+svcModule+`/internal/svc"`)
		}

		server, err := os.ReadFile(filepath.Join(svcDir, "internal", "server", "sampleserver.go"))
		if assert.NoError(t, err) {
			assert.Contains(t, string(server), `"`+libModule+`/sample"`)
		}

		logic, err := os.ReadFile(filepath.Join(svcDir, "internal", "logic", "greetlogic.go"))
		if assert.NoError(t, err) {
			assert.Contains(t, string(logic), `"`+libModule+`/sample"`)
			assert.Contains(t, string(logic), `"`+svcModule+`/internal/svc"`)
		}

		svc, err := os.ReadFile(filepath.Join(svcDir, "internal", "svc", "servicecontext.go"))
		if assert.NoError(t, err) {
			assert.Contains(t, string(svc), `"`+svcModule+`/internal/config"`)
		}

		assertNoGoFilesReferringTo(t, svcDir, root)
		assertNoGoMod(t, root)
		// the server does not get a client, it lives in the lib module.
		assert.NoDirExists(t, filepath.Join(svcDir, "sampleclient"))
	})

	t.Run("client in the lib module", func(t *testing.T) {
		zctx := &ZRpcContext{
			Src:            source,
			ProtocCmd:      protocCmd,
			GoOutput:       libDir,
			GrpcOutput:     libDir,
			Output:         libDir,
			ProjectContext: libCtx,

			IsGooglePlugin: true,
			IsGenClient:    true,
			ClientOnly:     true,
		}

		require.NoError(t, NewGenerator("gozero", false).Generate(zctx))

		client, err := os.ReadFile(filepath.Join(libDir, "sampleclient", "sample.go"))
		if assert.NoError(t, err) {
			assert.Contains(t, string(client), `"`+libModule+`/sample"`)
		}

		// pb files are named after the proto file.
		require.FileExists(t, filepath.Join(libDir, "sample", "service.pb.go"))
		require.FileExists(t, filepath.Join(libDir, "sample", "service_grpc.pb.go"))
		assert.NoDirExists(t, filepath.Join(libDir, "etc"))
		assert.NoDirExists(t, filepath.Join(libDir, "internal"))
		assertNoGoFilesReferringTo(t, libDir, root)
		assertNoGoMod(t, root)
	})
}

// assertNoGoFilesReferringTo fails if a generated file embeds the given
// directory path, which is what happens when a package path is computed
// from a directory outside of the module.
func assertNoGoFilesReferringTo(t *testing.T, dir, path string) {
	t.Helper()

	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") {
			return nil
		}

		content, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.Contains(string(content), path) {
			t.Errorf("%s refers to the directory %s", p, path)
		}
		return nil
	})
	assert.NoError(t, err)
}

func assertNoGoMod(t *testing.T, root string) {
	t.Helper()

	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == "go.mod" {
			t.Errorf("go.mod must not be created, found %s", p)
		}
		return nil
	})
	assert.NoError(t, err)
}
