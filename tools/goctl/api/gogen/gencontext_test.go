package gogen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/tools/goctl/util/ctx"
)

const contextApiContent = `type Request {
	Name string ` + "`path:\"name\"`" + `
}

type Response {
	Message string ` + "`json:\"message\"`" + `
}

service greet-api {
	@handler GreetHandler
	get /greet/from/:name(Request) returns (Response)
}
`

func TestDoGenProjectWithContext(t *testing.T) {
	const modulePath = "github.com/myorg/api-app"
	root := t.TempDir()
	apiFile := filepath.Join(root, "greet.api")
	assert.NoError(t, os.WriteFile(apiFile, []byte(contextApiContent), 0o644))
	moduleDir := filepath.Join(root, "api-app")
	serviceDir := filepath.Join(moduleDir, "greet")

	projectCtx, err := ctx.NewProjectContext(serviceDir, moduleDir, modulePath)
	assert.NoError(t, err)

	// the module dir does not even exist yet, and there is no go.mod anywhere.
	err = DoGenProjectWithContext(apiFile, serviceDir, projectCtx, "gozero", false, false)

	if !assert.NoError(t, err) {
		return
	}

	assertNoGoMod(t, root)

	mainFile := filepath.Join(serviceDir, "greet.go")
	content, err := os.ReadFile(mainFile)
	if !assert.NoError(t, err) {
		return
	}
	assert.Contains(t, string(content), `"`+modulePath+`/greet/internal/handler"`)
	assert.Contains(t, string(content), `"`+modulePath+`/greet/internal/svc"`)

	// routes.go is the handler package itself, so it imports svc but not handler.
	routes, err := os.ReadFile(filepath.Join(serviceDir, "internal", "handler", "routes.go"))
	if !assert.NoError(t, err) {
		return
	}
	assert.Contains(t, string(routes), `"`+modulePath+`/greet/internal/svc"`)

	svc, err := os.ReadFile(filepath.Join(serviceDir, "internal", "svc", "servicecontext.go"))
	if !assert.NoError(t, err) {
		return
	}
	assert.Contains(t, string(svc), `"`+modulePath+`/greet/internal/config"`)
}

func TestDoGenProjectWithContext_TypeGroup(t *testing.T) {
	// types used by a single group are written to a file named after the group
	// only when type grouping is on, otherwise everything goes to types.go.
	const groupedApi = `type Request {
	Name string ` + "`path:\"name\"`" + `
}

@server(
	group: greet
)
service greet-api {
	@handler GreetHandler
	get /greet/from/:name(Request)
}
`
	assertTypeFiles := func(t *testing.T, typeGroup bool) []string {
		t.Helper()

		root := t.TempDir()
		apiFile := filepath.Join(root, "greet.api")
		assert.NoError(t, os.WriteFile(apiFile, []byte(groupedApi), 0o644))
		projectCtx, err := ctx.NewProjectContext(root, root, "github.com/myorg/greet")
		assert.NoError(t, err)

		err = DoGenProjectWithContext(apiFile, root, projectCtx, "gozero", false, typeGroup)
		if !assert.NoError(t, err) {
			return nil
		}

		entries, err := os.ReadDir(filepath.Join(root, "internal", "types"))
		if !assert.NoError(t, err) {
			return nil
		}

		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		return names
	}

	t.Run("grouped", func(t *testing.T) {
		assert.Equal(t, []string{"greet.go"}, assertTypeFiles(t, true))
	})

	t.Run("not grouped", func(t *testing.T) {
		assert.Equal(t, []string{"types.go"}, assertTypeFiles(t, false))
	})
}

func TestDoGenProjectWithContext_NilContext(t *testing.T) {
	root := t.TempDir()
	apiFile := filepath.Join(root, "greet.api")
	assert.NoError(t, os.WriteFile(apiFile, []byte(contextApiContent), 0o644))

	err := DoGenProjectWithContext(apiFile, root, nil, "gozero", false, false)

	assert.Error(t, err)
}

func assertNoGoMod(t *testing.T, root string) {
	t.Helper()

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == "go.mod" {
			t.Errorf("go.mod must not be created, found %s", path)
		}
		return nil
	})
	assert.NoError(t, err)
}
