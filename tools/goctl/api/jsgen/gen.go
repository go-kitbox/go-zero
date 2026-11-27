package jsgen

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"text/template"

	"github.com/gookit/color"
	"github.com/spf13/cobra"
	"github.com/zeromicro/go-zero/tools/goctl/api/parser"
	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
	apiutil "github.com/zeromicro/go-zero/tools/goctl/api/util"
	"github.com/zeromicro/go-zero/tools/goctl/internal/version"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

var (
	errMissingAPI = errors.New("missing -api")
	errMissingDir = errors.New("missing -dir")
)

const (
	// defaultCaller is the name the request wrapper is imported as when no caller is given.
	defaultCaller = "webapi"
	// requestFile is the file of the request wrapper, it is only created when it does not
	// exist, so that it can be replaced by a project's own implementation.
	requestFile = "gocliRequest.js"
)

type (
	// routeData is what the template of the api file is given for a route.
	routeData struct {
		// Name is the name of the exported function.
		Name string
		// Method is the HTTP method, in lower case.
		Method string
		// Path is the path of the route as a template literal.
		Path string
		// Comment is the JSDoc comment of the function.
		Comment string
		// Params are the parameters of the function, Args the arguments passed
		// to the request wrapper, the path first.
		Params string
		Args   string
	}

	// handlerData is what the template of the api file is given.
	handlerData struct {
		Version string
		Imports string
		// Caller is the name the request wrapper is called as.
		Caller string
		Routes []routeData
	}
)

// JsCommand provides the entry to generate JavaScript code
func JsCommand(_ *cobra.Command, _ []string) error {
	if len(VarStringAPI) == 0 {
		return errMissingAPI
	}
	if len(VarStringDir) == 0 {
		return errMissingDir
	}

	return Gen(VarStringAPI, VarStringDir, VarStringCaller, VarBoolUnWrap)
}

// Gen generates the JavaScript code of apiFile into dir:
// the api file with one function per route, the request wrapper
// gocliRequest.js and, when the api has types, the file describing them.
// caller is the name the request wrapper is imported as, it defaults to webapi.
//
// The three files are rendered by the templates of the js category, see Category.
func Gen(apiFile, dir, caller string, unwrap bool) error {
	api, err := parser.Parse(apiFile)
	if err != nil {
		return err
	}

	if err := api.Validate(); err != nil {
		return err
	}

	api.Service = api.Service.JoinPrefix()
	if err := pathx.MkdirIfNotExist(dir); err != nil {
		return err
	}
	if err := genRequest(dir); err != nil {
		return err
	}
	if err := genHandler(dir, caller, api, unwrap); err != nil {
		return err
	}
	if err := genComponents(dir, api); err != nil {
		return err
	}

	fmt.Println(color.Green.Render("Done."))
	return nil
}

// genRequest writes the request wrapper, unless it is already there.
func genRequest(dir string) error {
	filename := path.Join(dir, requestFile)
	if pathx.FileExists(filename) {
		return nil
	}

	text, err := pathx.LoadTemplate(category, requestTemplateFile, requestTemplate)
	if err != nil {
		return err
	}
	return os.WriteFile(filename, []byte(text), 0o644)
}

// genHandler writes the api file, with one function per route.
func genHandler(dir, caller string, api *spec.ApiSpec, unwrap bool) error {
	filename := strings.Replace(api.Service.Name, "-api", "", 1) + ".js"
	if err := pathx.RemoveIfExist(path.Join(dir, filename)); err != nil {
		return err
	}
	fp, created, err := apiutil.MaybeCreateFile(dir, "", filename)
	if err != nil {
		return err
	}
	if !created {
		return nil
	}
	defer fp.Close()

	if len(caller) == 0 {
		caller = defaultCaller
	}
	importCaller := caller
	if unwrap {
		importCaller = "{ " + importCaller + " }"
	}

	// ES modules need the extension of the imported file.
	imports := `import ` + importCaller + ` from "./` + requestFile + `"`
	if len(api.Types) != 0 {
		componentFile := apiutil.ComponentName(api) + ".js"
		imports += fmt.Sprintf("%simport * as components from \"./%s\"", pathx.NL, componentFile)
		imports += fmt.Sprintf("%sexport * from \"./%s\"", pathx.NL, componentFile)
	}

	routes, err := buildRoutes(api)
	if err != nil {
		return err
	}

	text, err := pathx.LoadTemplate(category, handlerTemplateFile, handlerTemplate)
	if err != nil {
		return err
	}
	buffer, err := render(text, handlerData{
		Version: version.BuildVersion,
		Imports: imports,
		Caller:  caller,
		Routes:  routes,
	})
	if err != nil {
		return err
	}

	_, err = fp.WriteString(buffer.String())
	return err
}

// genComponents writes the file describing the types, when the api has any.
func genComponents(dir string, api *spec.ApiSpec) error {
	if len(api.Types) == 0 {
		return nil
	}

	types, err := buildTypes(api.Types)
	if err != nil {
		return err
	}

	outputFile := apiutil.ComponentName(api) + ".js"
	if err := pathx.RemoveIfExist(path.Join(dir, outputFile)); err != nil {
		return err
	}
	fp, created, err := apiutil.MaybeCreateFile(dir, "", outputFile)
	if err != nil {
		return err
	}
	if !created {
		return nil
	}
	defer fp.Close()

	text, err := pathx.LoadTemplate(category, componentsTemplateFile, componentsTemplate)
	if err != nil {
		return err
	}
	buffer, err := render(text, map[string]string{
		"Types":   types,
		"Version": version.BuildVersion,
	})
	if err != nil {
		return err
	}

	_, err = fp.WriteString(buffer.String())
	return err
}

// buildRoutes describes every route of the api as a function calling the
// request wrapper. The parameters follow the ones of the TypeScript client,
// without the types: the query parameters, the body, the headers, then the
// path variables.
func buildRoutes(api *spec.ApiSpec) ([]routeData, error) {
	var routes []routeData
	for _, group := range api.Service.Groups {
		for _, route := range group.Routes {
			if len(route.Handler) == 0 {
				return nil, fmt.Errorf("missing handler annotation for route %q", route.Path)
			}

			data := routeData{
				Name:   apiutil.RouteHandlerName(route),
				Method: strings.ToLower(route.Method),
				Path:   apiutil.RoutePath(route, group),
				Args:   apiutil.RoutePath(route, group),
			}

			var params, doc []string
			if route.RequestType != nil {
				requestType, err := goTypeToJs(route.RequestType, true)
				if err != nil {
					return nil, err
				}

				// addParam adds a parameter of the function which is passed on
				// to the request wrapper.
				addParam := func(name, ty string) {
					params = append(params, name)
					data.Args += ", " + name
					doc = append(doc, " * @param {"+ty+"} "+name)
				}
				if apiutil.RouteHasParams(route) {
					addParam("params", requestType+"Params")
				}
				if apiutil.RouteHasBody(route) {
					addParam("req", requestType)
				}
				if apiutil.RouteHasHeader(route) {
					addParam("headers", requestType+"Headers")
				}

				// a path variable is filled into the path, it is not passed on.
				for _, member := range apiutil.RouteTagMembers(route, apiutil.PathTagKey) {
					ty, err := goTypeToJs(member.Type, true)
					if err != nil {
						return nil, err
					}
					name := apiutil.MemberTagName(member, apiutil.PathTagKey)
					params = append(params, name)
					doc = append(doc, " * @param {"+ty+"} "+name)
				}
			}

			returns := "null"
			if len(route.ResponseTypeName()) > 0 {
				responseType, err := goTypeToJs(route.ResponseType, true)
				if err != nil {
					return nil, err
				}
				returns = responseType
			}

			data.Params = strings.Join(params, ", ")
			data.Comment = commentForRoute(route, doc, returns)
			routes = append(routes, data)
		}
	}

	return routes, nil
}

// commentForRoute is the JSDoc comment of the function of a route.
func commentForRoute(route spec.Route, params []string, returns string) string {
	var builder strings.Builder
	builder.WriteString("/**")
	if doc := route.JoinedDoc(); len(doc) > 0 {
		builder.WriteString("\n * @description " + doc)
	}
	for _, param := range params {
		builder.WriteString("\n" + param)
	}
	builder.WriteString("\n * @returns {Promise<" + returns + ">}")
	builder.WriteString("\n */")
	return builder.String()
}

// render executes a template and returns its output with a single final newline.
func render(text string, data any) (*bytes.Buffer, error) {
	buffer := new(bytes.Buffer)
	if err := template.Must(template.New("js").Parse(text)).Execute(buffer, data); err != nil {
		return nil, err
	}

	output := strings.TrimSpace(buffer.String()) + pathx.NL
	return bytes.NewBufferString(output), nil
}
