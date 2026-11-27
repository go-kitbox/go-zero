package workspace

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/zeromicro/go-zero/tools/goctl/api/dartgen"
	"github.com/zeromicro/go-zero/tools/goctl/api/gogen"
	"github.com/zeromicro/go-zero/tools/goctl/api/jsgen"
	"github.com/zeromicro/go-zero/tools/goctl/api/swagger"
	"github.com/zeromicro/go-zero/tools/goctl/api/tsgen"
	"github.com/zeromicro/go-zero/tools/goctl/rpc/generator"
	"github.com/zeromicro/go-zero/tools/goctl/util/ctx"
	"github.com/zeromicro/go-zero/tools/goctl/util/format"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

// The categories a step belongs to, they are also the values of --only.
// The categories are run in this order.
const (
	CategoryModel = "model"
	CategoryRPC   = "rpc"
	CategoryAPI   = "api"
)

var categories = []string{CategoryModel, CategoryRPC, CategoryAPI}

// defaultStyle is the naming format used when neither the config nor the entry sets one.
const defaultStyle = "gozero"

type (
	// Step is one command run by goctl workspace.
	Step struct {
		Category string
		// Group and Entry locate the step in the config, for logs and errors.
		Group string
		Entry string
		Title string
		// Command is the equivalent command line, shown with --verbose and --dry-run.
		Command string
		Run     func() error
	}

	// Plan is everything goctl workspace is going to do.
	Plan struct {
		// Output is the absolute root directory of all the output directories.
		Output string
		// DirTpl is the absolute directory of the custom templates, empty if not set.
		DirTpl string
		// Modules maps the root directory of each module to its package name.
		Modules map[string]string
		Steps   []*Step
	}

	// Options are the options of the command line.
	Options struct {
		DryRun  bool
		Verbose bool
		Only    []string
	}
)

// BuildPlan validates the config and resolves it into the steps to run.
// All the problems found are returned together, so that they can be fixed in one go.
func BuildPlan(configPath string, cfg *Config, opts Options) (*Plan, []error) {
	cfgDir, err := pathx.ResolvePath(filepath.Dir(configPath))
	if err != nil {
		return nil, []error{err}
	}

	plan := &Plan{Modules: make(map[string]string)}
	b := &builder{
		cfg:    cfg.Generate,
		opts:   opts,
		cfgDir: cfgDir,
		plan:   plan,
	}

	for _, category := range opts.Only {
		if !slices.Contains(categories, category) {
			b.errorf("--only", "unknown category %q, expected one of %s",
				category, strings.Join(categories, ", "))
		}
	}

	output := b.cfg.Output
	if output == "" {
		output = "."
	}
	if plan.Output, err = b.resolve(output); err != nil {
		b.errorf("generate.output", "%v", err)
	}

	if b.cfg.DirTpl != "" {
		dir, err := b.resolve(b.cfg.DirTpl)
		if err != nil {
			b.errorf("generate.dir_tpl", "%v", err)
		} else if !isDir(dir) {
			b.errorf("generate.dir_tpl", "%s is not a directory", b.display(dir))
		} else {
			plan.DirTpl = dir
		}
	}

	// The config is validated in the order it is written, so that the problems
	// are reported in that order, then the steps are sorted in the order they run.
	b.buildAPI()
	b.buildRPC()
	b.buildModel()
	slices.SortStableFunc(b.steps, func(a, b *Step) int {
		return cmp.Compare(slices.Index(categories, a.Category), slices.Index(categories, b.Category))
	})

	plan.Steps = b.steps
	return plan, b.errs
}

// builder collects the steps and the problems of a config.
type builder struct {
	cfg    *Generate
	opts   Options
	cfgDir string
	plan   *Plan
	steps  []*Step
	errs   []error
}

func (b *builder) buildAPI() {
	for gi, group := range b.cfg.API {
		gl := groupLabel(CategoryAPI, gi, group.Name)

		// every require is called, so that every missing key is reported.
		valid := b.require(gl, "module", group.Module != "")
		valid = b.require(gl, "dir_api", group.DirAPI != "") && valid
		valid = b.require(gl, "apis", len(group.APIs) > 0) && valid
		if !valid {
			continue
		}

		moduleRoot := b.join(b.plan.Output, group.DirAPI)
		b.addModule(gl, moduleRoot, group.Module)

		seen := make(map[string]string)
		for ei, entry := range group.APIs {
			el := fmt.Sprintf("%s.apis[%d]", gl, ei)

			valid := b.require(el, "idl", entry.IDL != "")
			valid = b.require(el, "dir", entry.Dir != "") && valid
			if prev, ok := seen[entry.Dir]; ok && entry.Dir != "" {
				b.errorf(el, "dir %q is already used by apis[%s]", entry.Dir, prev)
				valid = false
			}
			if !valid {
				continue
			}

			idl, ok := b.inputFile(el, "idl", entry.IDL)
			if !ok {
				continue
			}
			style, ok := b.style(el, entry.Style)
			if !ok {
				continue
			}

			serviceDir := b.join(moduleRoot, entry.Dir)
			modulePath, moduleDir := group.Module, moduleRoot
			if entry.Module != "" {
				modulePath, moduleDir = entry.Module, serviceDir
				b.addModule(el, moduleDir, modulePath)
			}
			projectCtx, err := ctx.NewProjectContext(serviceDir, moduleDir, modulePath)
			if err != nil {
				b.errorf(el, "%v", err)
				continue
			}

			// The directory is reserved by a valid entry only, an invalid one
			// must not make the following entries look like duplicates.
			seen[entry.Dir] = strconv.Itoa(ei)

			b.addStep(CategoryAPI, gl, entry.IDL, "go",
				fmt.Sprintf("goctl api go -api %s -dir %s -style %s%s%s",
					b.display(idl), b.display(serviceDir), style,
					boolFlag(entry.Test, " -test"), boolFlag(entry.TypeGroup, " -type-group")),
				func() error {
					return gogen.DoGenProjectWithContext(idl, serviceDir, projectCtx,
						style, entry.Test, entry.TypeGroup)
				})

			if entry.SwaggerDir != "" {
				dir := b.join(b.plan.Output, entry.SwaggerDir)
				command := fmt.Sprintf("goctl api swagger -api %s -dir %s%s%s",
					b.display(idl), b.display(dir),
					stringFlag(entry.SwaggerFilename, " -filename "), boolFlag(entry.SwaggerYAML, " -yaml"))
				b.addStep(CategoryAPI, gl, entry.IDL, "swagger", command, func() error {
					return swagger.Gen(idl, dir, entry.SwaggerFilename, entry.SwaggerYAML)
				})
			}

			if entry.DartDir != "" {
				dir := b.join(b.plan.Output, entry.DartDir)
				command := fmt.Sprintf("goctl api dart -api %s -dir %s%s%s%s",
					b.display(idl), b.display(dir),
					stringFlag(entry.DartHostname, " -hostname "), stringFlag(entry.DartScheme, " -scheme "),
					boolFlag(entry.DartLegacy, " -legacy"))
				b.addStep(CategoryAPI, gl, entry.IDL, "dart", command, func() error {
					return dartgen.Gen(idl, dir, entry.DartHostname, entry.DartScheme, entry.DartLegacy)
				})
			}

			if entry.TSDir != "" {
				dir := b.join(b.plan.Output, entry.TSDir)
				command := fmt.Sprintf("goctl api ts -api %s -dir %s%s%s",
					b.display(idl), b.display(dir),
					stringFlag(entry.TSCaller, " -caller "), boolFlag(entry.TSUnwrap, " -unwrap"))
				b.addStep(CategoryAPI, gl, entry.IDL, "ts", command, func() error {
					return tsgen.Gen(idl, dir, entry.TSCaller, entry.TSUnwrap)
				})
			}

			if entry.JSDir != "" {
				dir := b.join(b.plan.Output, entry.JSDir)
				command := fmt.Sprintf("goctl api js -api %s -dir %s%s%s",
					b.display(idl), b.display(dir),
					stringFlag(entry.JSCaller, " -caller "), boolFlag(entry.JSUnwrap, " -unwrap"))
				b.addStep(CategoryAPI, gl, entry.IDL, "js", command, func() error {
					return jsgen.Gen(idl, dir, entry.JSCaller, entry.JSUnwrap)
				})
			}
		}
	}
}

func (b *builder) buildRPC() {
	for gi, group := range b.cfg.RPC {
		gl := groupLabel(CategoryRPC, gi, group.Name)

		// every require is called, so that every missing key is reported.
		valid := b.require(gl, "module", group.Module != "")
		valid = b.require(gl, "dir_rpc", group.DirRPC != "") && valid
		valid = b.require(gl, "protos", len(group.Protos) > 0) && valid
		if group.DirLib != "" && group.ModuleLib == "" {
			b.errorf(gl, "missing module_lib, it is required by dir_lib")
			valid = false
		}
		if !valid {
			continue
		}

		withLib := group.DirLib != ""
		rpcRoot := b.join(b.plan.Output, group.DirRPC)
		b.addModule(gl, rpcRoot, group.Module)

		libRoot := ""
		if withLib {
			libRoot = b.join(b.plan.Output, group.DirLib)
			b.addModule(gl, libRoot, group.ModuleLib)
		}

		seen := make(map[string]string)
		for ei, entry := range group.Protos {
			el := fmt.Sprintf("%s.protos[%d]", gl, ei)

			valid := b.require(el, "idl", entry.IDL != "")
			valid = b.require(el, "dir", entry.Dir != "") && valid
			if !withLib && entry.ClientOnly && !entry.GenClient() {
				b.errorf(el, "client_only cannot be combined with client: false")
				valid = false
			}
			if prev, ok := seen[entry.Dir]; ok && entry.Dir != "" {
				b.errorf(el, "dir %q is already used by protos[%s]", entry.Dir, prev)
				valid = false
			}
			if !valid {
				continue
			}

			idl, ok := b.inputFile(el, "idl", entry.IDL)
			if !ok {
				continue
			}
			style, ok := b.style(el, entry.Style)
			if !ok {
				continue
			}
			protoPaths := make([]string, 0, len(entry.ProtoPath))
			for _, p := range entry.ProtoPath {
				path, err := b.resolve(p)
				if err != nil {
					b.errorf(el, "proto_path %q: %v", p, err)
					continue
				}
				if !isDir(path) {
					b.errorf(el, "proto_path %q is not a directory", p)
					continue
				}
				protoPaths = append(protoPaths, path)
			}

			serverDir := b.join(rpcRoot, entry.Dir)
			serverModule, serverModuleDir := group.Module, rpcRoot
			if entry.Module != "" {
				serverModule, serverModuleDir = entry.Module, serverDir
				b.addModule(el, serverDir, entry.Module)
			}
			serverCtx, err := ctx.NewProjectContext(serverDir, serverModuleDir, serverModule)
			if err != nil {
				b.errorf(el, "%v", err)
				continue
			}

			// The directory is reserved by a valid entry only, an invalid one
			// must not make the following entries look like duplicates.
			seen[entry.Dir] = strconv.Itoa(ei)

			// protocCmd is the protoc command of a generation writing its pb files into goOut.
			// The directory of the proto is always a search path, protoc requires the
			// proto file to be inside one of them.
			protocCmd := func(goOut string) string {
				var cmd strings.Builder
				fmt.Fprintf(&cmd, "protoc -I=%q %q", filepath.ToSlash(filepath.Dir(idl)), filepath.ToSlash(idl))
				for _, p := range protoPaths {
					fmt.Fprintf(&cmd, " --proto_path=%q", filepath.ToSlash(p))
				}
				fmt.Fprintf(&cmd, " --go_out=%q --go-grpc_out=%q",
					filepath.ToSlash(goOut), filepath.ToSlash(goOut))
				return cmd.String()
			}
			flags := boolFlag(entry.Multiple, " -multiple")

			if !withLib {
				zctx := &generator.ZRpcContext{
					Src:        idl,
					ProtocCmd:  protocCmd(serverDir),
					GoOutput:   serverDir,
					GrpcOutput: serverDir,
					Output:     serverDir,

					IsGooglePlugin: true,
					IsGenClient:    entry.GenClient(),
					ClientOnly:     entry.ClientOnly,
					Multiple:       entry.Multiple,
					ProtoPaths:     protoPaths,
					ProjectContext: serverCtx,
				}
				b.addStep(CategoryRPC, gl, entry.IDL, "protoc",
					fmt.Sprintf("goctl rpc protoc %s --go_out=%s --go-grpc_out=%s --zrpc_out=%s%s%s%s%s",
						b.display(idl), b.display(serverDir), b.display(serverDir), b.display(serverDir),
						b.protoPathFlags(protoPaths), flags,
						boolFlag(!entry.GenClient(), " --client=false"), boolFlag(entry.ClientOnly, " --client-only")),
					func() error {
						return b.generate(style, zctx)
					})
				continue
			}

			// The pb and client code goes into the lib module, the server skeleton
			// into the rpc module, the server refers to the pb code by the lib package name.
			libDir := b.join(libRoot, entry.Dir)
			libModule, libModuleDir := group.ModuleLib, libRoot
			if entry.ModuleLib != "" {
				libModule, libModuleDir = entry.ModuleLib, libDir
				b.addModule(el, libDir, entry.ModuleLib)
			}
			libCtx, err := ctx.NewProjectContext(libDir, libModuleDir, libModule)
			if err != nil {
				b.errorf(el, "%v", err)
				continue
			}

			if !entry.ClientOnly {
				zctx := &generator.ZRpcContext{
					Src:        idl,
					ProtocCmd:  protocCmd(libDir),
					GoOutput:   libDir,
					GrpcOutput: libDir,
					Output:     serverDir,

					IsGooglePlugin: true,
					Multiple:       entry.Multiple,
					ProtoPaths:     protoPaths,
					ProjectContext: serverCtx,
					PbModulePath:   libModule,
					PbModuleDir:    libModuleDir,
				}
				b.addStep(CategoryRPC, gl, entry.IDL, "server",
					fmt.Sprintf("goctl rpc protoc %s --client=false --go_out=%s --go-grpc_out=%s --zrpc_out=%s%s%s",
						b.display(idl), b.display(libDir), b.display(libDir), b.display(serverDir),
						b.protoPathFlags(protoPaths), flags),
					func() error {
						return b.generate(style, zctx)
					})
			}

			zctx := &generator.ZRpcContext{
				Src:        idl,
				ProtocCmd:  protocCmd(libDir),
				GoOutput:   libDir,
				GrpcOutput: libDir,
				Output:     libDir,

				IsGooglePlugin: true,
				IsGenClient:    true,
				ClientOnly:     true,
				Multiple:       entry.Multiple,
				ProtoPaths:     protoPaths,
				ProjectContext: libCtx,
			}
			b.addStep(CategoryRPC, gl, entry.IDL, "lib",
				fmt.Sprintf("goctl rpc protoc %s --client-only --go_out=%s --go-grpc_out=%s --zrpc_out=%s%s%s",
					b.display(idl), b.display(libDir), b.display(libDir), b.display(libDir),
					b.protoPathFlags(protoPaths), flags),
				func() error {
					return generator.NewGenerator(style, b.opts.Verbose).Generate(zctx)
				})
		}
	}
}

// generate runs an rpc generation. Like the command line, the directories the
// pb files are written to are created first, protoc cannot write into a
// directory that does not exist.
func (b *builder) generate(style string, zctx *generator.ZRpcContext) error {
	for _, dir := range []string{zctx.GoOutput, zctx.GrpcOutput} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	return generator.NewGenerator(style, b.opts.Verbose).Generate(zctx)
}

func (b *builder) addStep(category, group, entry, title, command string, run func() error) {
	b.steps = append(b.steps, &Step{
		Category: category,
		Group:    group,
		Entry:    entry,
		Title:    title,
		Command:  command,
		Run:      run,
	})
}

func (b *builder) addModule(location, dir, module string) {
	if !validModulePath(module) {
		b.errorf(location, "invalid module %q", module)
		return
	}
	if prev, ok := b.plan.Modules[dir]; ok && prev != module {
		b.errorf(location, "%s is the root directory of both %s and %s, they must be in different directories",
			b.display(dir), prev, module)
		return
	}
	b.plan.Modules[dir] = module
}

func (b *builder) errorf(location, format string, args ...any) {
	b.errs = append(b.errs, fmt.Errorf("%s: %s", location, fmt.Sprintf(format, args...)))
}

// require reports a missing key and tells whether it is set.
func (b *builder) require(location, key string, set bool) bool {
	if !set {
		b.errorf(location, "missing %s", key)
	}
	return set
}

// resolve returns the absolute path of a path of the config file.
func (b *builder) resolve(path string) (string, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(b.cfgDir, path)
	}
	return pathx.ResolvePath(path)
}

// join returns path when it is absolute, otherwise path relative to base.
func (b *builder) join(base, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(base, path)
}

// display returns the path relative to the config file when possible.
func (b *builder) display(path string) string {
	if rel, err := filepath.Rel(b.cfgDir, path); err == nil && rel != ".." &&
		!strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(path)
}

// inputFile returns the absolute path of an input file of the config.
func (b *builder) inputFile(location, key, path string) (string, bool) {
	abs, err := b.resolve(path)
	if err != nil {
		b.errorf(location, "%s %q: %v", key, path, err)
		return "", false
	}
	if info, err := os.Stat(abs); err != nil {
		b.errorf(location, "%s %q: %v", key, path, err)
		return "", false
	} else if info.IsDir() {
		b.errorf(location, "%s %q is a directory", key, path)
		return "", false
	}
	return abs, true
}

// style returns the naming format of an entry, falling back to the global one.
func (b *builder) style(location, entryStyle string) (string, bool) {
	style := entryStyle
	if style == "" {
		style = b.cfg.Style
	}
	if style == "" {
		style = defaultStyle
	}
	if _, err := format.FileNamingFormat(style, "x"); err != nil {
		b.errorf(location, "invalid style %q", style)
		return "", false
	}
	return style, true
}

func (b *builder) protoPathFlags(protoPaths []string) string {
	var flags strings.Builder
	for _, p := range protoPaths {
		fmt.Fprintf(&flags, " -I %s", b.display(p))
	}
	return flags.String()
}

func groupLabel(category string, index int, name string) string {
	if name != "" {
		return fmt.Sprintf("%s.%s", category, name)
	}
	return fmt.Sprintf("%s[%d]", category, index)
}

// validModulePath reports whether module looks like a Go module path.
func validModulePath(module string) bool {
	return module != "" && !strings.ContainsAny(module, " \t\n\"'\\") &&
		!strings.HasPrefix(module, "/") && !strings.HasSuffix(module, "/")
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func boolFlag(on bool, flag string) string {
	if on {
		return flag
	}
	return ""
}

func stringFlag(value, flag string) string {
	if value == "" {
		return ""
	}
	return flag + value
}

// stepError lists all the problems of a config.
type stepError struct {
	errs []error
}

func (e *stepError) Error() string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "%d problems found in the config, nothing was generated:", len(e.errs))
	for _, err := range e.errs {
		fmt.Fprintf(&builder, "\n  %s", err)
	}
	return builder.String()
}

func newStepError(errs []error) error {
	return &stepError{errs: errs}
}
