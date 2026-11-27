package workspace

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/zeromicro/go-zero/tools/goctl/model/gormgen"
)

func (b *builder) buildModel() {
	for mi, model := range b.cfg.Model {
		ml := groupLabel(CategoryModel, mi, model.Name)

		// every require is called, so that every missing key is reported.
		valid := b.require(ml, "module", model.Module != "")
		valid = b.require(ml, "dir", model.Dir != "") && valid
		valid = b.require(ml, "datasource", model.Source != nil) && valid
		if !valid {
			continue
		}

		dir := b.join(b.plan.Output, model.Dir)
		b.addModule(ml, dir, model.Module)

		expanded, err := model.Source.expand()
		if err != nil {
			b.errorf(ml, "datasource: %v", err)
			continue
		}
		source := expanded.source()
		if err := source.Validate(); err != nil {
			b.errorf(ml, "datasource: %v", err)
			continue
		}

		// the patterns are compiled upfront, an invalid one stops the whole run.
		patternsValid := true
		for key, patterns := range map[string]PatternList{"tables": model.Tables, "exclude": model.Exclude} {
			if _, err := gormgen.CompilePatterns(key, patterns); err != nil {
				b.errorf(ml, "%v", err)
				patternsValid = false
			}
		}
		if !patternsValid {
			continue
		}

		modelPkg, queryPkg := model.ModelPkg, model.QueryPkg
		if modelPkg == "" {
			modelPkg = gormgen.DefaultModelPkg
		}
		if queryPkg == "" {
			queryPkg = gormgen.DefaultQueryPkg
		}
		if modelPkg == queryPkg {
			b.errorf(ml, "model_pkg and query_pkg cannot have the same name")
			continue
		}

		b.addStep(CategoryModel, ml, expanded.Name(), "gorm",
			fmt.Sprintf("gorm-gen tables=%v exclude=%v -> %s (%s, %s)",
				patternList(model.Tables), patternList(model.Exclude),
				b.display(dir), modelPkg, queryPkg),
			func() error {
				_, err := gormgen.Generate(&gormgen.Context{
					Dir:        dir,
					ModulePath: model.Module,
					ModelPkg:   modelPkg,
					QueryPkg:   queryPkg,
					Source:     source,
					Tables:     model.Tables,
					Exclude:    model.Exclude,
					Prune:      model.Prune,
				})
				return err
			})
	}
}

// source converts the data source of the config into the one of the generator.
func (s DataSource) source() gormgen.Source {
	return gormgen.Source{
		URL:      s.URL,
		Host:     s.Host,
		Port:     s.Port,
		User:     s.User,
		Password: s.Password,
		DBName:   s.DBName,
		SSLMode:  s.SSLMode,
		Schema:   s.Schema,
	}
}

// Name tells the data sources apart in messages. It never contains credentials:
// it is the database name, or the host and the database of a connection string.
func (s DataSource) Name() string {
	if s.DBName != "" {
		return s.DBName
	}
	if u, err := url.Parse(s.URL); err == nil && u.Host != "" {
		return u.Host + u.Path
	}
	return "database"
}

func patternList(patterns PatternList) string {
	if len(patterns) == 0 {
		return "[]"
	}
	return "[" + strings.Join(patterns, ", ") + "]"
}
