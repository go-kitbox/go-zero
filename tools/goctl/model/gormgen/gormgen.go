package gormgen

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/iancoleman/strcase"
	"gorm.io/driver/postgres"
	"gorm.io/gen"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// The defaults of the package names and of the schema.
const (
	DefaultModelPkg = "model"
	DefaultQueryPkg = "query"
	DefaultSchema   = "public"
)

// Context describes a GORM model and query generation.
type Context struct {
	// Dir is the directory the model and the query packages are generated into,
	// <Dir>/<ModelPkg> and <Dir>/<QueryPkg>.
	Dir string
	// ModulePath is the package name of Dir. The query code imports the model
	// package by <ModulePath>/<ModelPkg>.
	ModulePath string
	// ModelPkg and QueryPkg are the names of the generated packages,
	// they default to model and query.
	ModelPkg string
	QueryPkg string
	// Source describes the database the table structures are read from.
	Source Source
	// Tables limits the generation to the tables matching one of the regular
	// expressions, which are matched against the whole table name.
	// Empty means every table.
	Tables []string
	// Exclude leaves out the tables matching one of the regular expressions.
	Exclude []string
	// Prune deletes the generated files of the tables that are not generated this time.
	Prune bool
	// Out receives the messages of the generation, it defaults to os.Stdout.
	Out io.Writer
}

// Result tells what a generation did.
type Result struct {
	// Tables are the tables the code was generated for.
	Tables []string
	// Pruned are the files deleted because their table was not generated this time.
	Pruned []string
	// MissingRequires are the modules the generated code needs and that are not
	// declared in the go.mod of Dir.
	MissingRequires []string
}

// requiredModules are needed by the generated code, the go.mod of Dir must declare them.
var requiredModules = []string{
	"gorm.io/gorm",
	"gorm.io/gen",
	"gorm.io/plugin/dbresolver",
	"github.com/shopspring/decimal",
}

// Generate reads the table structures of the database and generates the GORM
// model and query code of the matching tables into ctx.Dir.
//
// The tables are only read, the database is never written. The module path
// comes from ctx.ModulePath, go.mod is neither read to find it nor created.
func Generate(ctx *Context) (*Result, error) {
	if err := ctx.validate(); err != nil {
		return nil, err
	}

	include, err := CompilePatterns("tables", ctx.Tables)
	if err != nil {
		return nil, err
	}
	exclude, err := CompilePatterns("exclude", ctx.Exclude)
	if err != nil {
		return nil, err
	}

	// gorm gen runs go list to find the import path of the model package. Without
	// an explicit GOWORK the workspace mode is turned off, so that the generation
	// also works for a directory which is not in a go.work.
	restore, err := withoutGoWork()
	if err != nil {
		return nil, err
	}
	defer restore()

	db, err := Open(ctx.Source)
	if err != nil {
		return nil, fmt.Errorf("connecting to PostgreSQL: %w", err)
	}
	defer func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}()

	all, err := db.Migrator().GetTables()
	if err != nil {
		return nil, fmt.Errorf("reading the tables: %w", err)
	}

	result := &Result{Tables: FilterTables(all, include, exclude)}
	out := ctx.output()
	fmt.Fprintf(out, "%d tables match (schema %s, %d tables in the database)\n",
		len(result.Tables), ctx.Source.Schema, len(all))
	for _, table := range result.Tables {
		fmt.Fprintln(out, "  -", table)
	}
	if len(result.Tables) == 0 {
		return nil, errors.New("no table matches")
	}

	modelDir := ctx.ModelDir()
	queryDir := ctx.QueryDir()
	generate(db, result.Tables, modelDir, queryDir)

	// gorm gen relies on go list for the import path of the model package: when
	// it cannot find it the import is missing, when it finds another one the
	// import is wrong. It is enforced here from the module path of the config.
	fixed, inserted, err := FixModelImport(queryDir, ctx.ModelPkg, ctx.ModelImportPath())
	if err != nil {
		return nil, err
	}
	if fixed+inserted > 0 {
		fmt.Fprintf(out, "the import of the %s package was fixed in %d query files (%d corrected, %d added): %s\n",
			ctx.ModelPkg, fixed+inserted, fixed, inserted, ctx.ModelImportPath())
	}

	keep := make(map[string]bool, len(result.Tables))
	for _, table := range result.Tables {
		keep[strings.ToLower(table)] = true
	}
	for _, dir := range []string{modelDir, queryDir} {
		stale := StaleFiles(dir, keep)
		for _, path := range stale {
			if !ctx.Prune {
				fmt.Fprintf(out, "note: %s does not belong to the generated tables (renamed or dropped table?), set prune to delete it\n", path)
				continue
			}
			if err := os.Remove(path); err != nil {
				fmt.Fprintf(out, "failed to delete %s: %v\n", path, err)
				continue
			}
			fmt.Fprintf(out, "deleted %s\n", path)
			result.Pruned = append(result.Pruned, path)
		}
	}

	result.MissingRequires = MissingRequires(ctx.Dir)
	if len(result.MissingRequires) > 0 {
		fmt.Fprintf(out, "note: %s does not declare the modules the generated code needs, add them before building:\n",
			filepath.Join(ctx.Dir, "go.mod"))
		for _, module := range result.MissingRequires {
			fmt.Fprintln(out, "  -", module)
		}
	}

	fmt.Fprintf(out, "generated into %s\n", modelDir)
	fmt.Fprintf(out, "generated into %s\n", queryDir)
	return result, nil
}

func (c *Context) validate() error {
	switch {
	case c.Dir == "":
		return errors.New("the directory is empty")
	case c.ModulePath == "":
		return errors.New("the module path is empty")
	}
	if c.ModelPkg == "" {
		c.ModelPkg = DefaultModelPkg
	}
	if c.QueryPkg == "" {
		c.QueryPkg = DefaultQueryPkg
	}
	if c.QueryPkg == c.ModelPkg {
		return errors.New("the model package and the query package cannot have the same name")
	}
	if c.Source.Schema == "" {
		c.Source.Schema = DefaultSchema
	}

	return c.Source.Validate()
}

// ModelDir is the directory of the model package.
func (c *Context) ModelDir() string {
	return filepath.Join(c.Dir, c.ModelPkg)
}

// QueryDir is the directory of the query package.
func (c *Context) QueryDir() string {
	return filepath.Join(c.Dir, c.QueryPkg)
}

// ModelImportPath is the import path of the model package.
func (c *Context) ModelImportPath() string {
	return c.ModulePath + "/" + c.ModelPkg
}

func (c *Context) output() io.Writer {
	if c.Out == nil {
		return os.Stdout
	}
	return c.Out
}

// withoutGoWork turns the workspace mode off when GOWORK is not set and returns
// the function restoring the environment.
func withoutGoWork() (func(), error) {
	if os.Getenv("GOWORK") != "" {
		return func() {}, nil
	}
	if err := os.Setenv("GOWORK", "off"); err != nil {
		return nil, err
	}
	return func() { _ = os.Unsetenv("GOWORK") }, nil
}

// Open connects to the database described by source.
func Open(source Source) (*gorm.DB, error) {
	return gorm.Open(postgres.Open(source.DSN()), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
}

// generate writes the model code into modelDir and the query code into queryDir.
func generate(db *gorm.DB, tables []string, modelDir, queryDir string) {
	g := gen.NewGenerator(gen.Config{
		OutPath:      queryDir, // where the query code is written
		ModelPkgPath: modelDir, // where the model code is written
		Mode:         gen.WithQueryInterface | gen.WithDefaultQuery,
		// nullable columns are pointers
		FieldNullable: true,
		// columns whose default differs from the zero value are pointers,
		// so that the zero value can be written explicitly
		FieldCoverable: true,
		// PostgreSQL has no unsigned types, this one has no effect
		FieldSignable: false,
		// the gorm tags carry the indexes and the column types
		FieldWithIndexTag: true,
		FieldWithTypeTag:  true,
	})

	// the json tags are lower camel case
	g.WithJSONTagNameStrategy(strcase.ToLowerCamel)
	g.WithImportPkgPath("github.com/shopspring/decimal")
	g.WithDataTypeMap(typeMap())
	g.UseDB(db)

	models := make([]any, 0, len(tables))
	for _, table := range tables {
		models = append(models, g.GenerateModel(table))
	}
	g.ApplyBasic(models...)
	g.Execute()
}
