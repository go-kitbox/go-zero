package jsgen

import (
	_ "embed"
	"fmt"

	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

const (
	// category is the category of the templates, the ones of goctl api js.
	// They can be overridden by files in <template home>/js.
	category               = "js"
	handlerTemplateFile    = "handler.tpl"
	componentsTemplateFile = "components.tpl"
	requestTemplateFile    = "request.tpl"
)

var (
	//go:embed handler.tpl
	handlerTemplate string

	//go:embed components.tpl
	componentsTemplate string

	//go:embed request.tpl
	requestTemplate string
)

var templates = map[string]string{
	handlerTemplateFile:    handlerTemplate,
	componentsTemplateFile: componentsTemplate,
	requestTemplateFile:    requestTemplate,
}

// Category returns the category of the JavaScript templates.
func Category() string {
	return category
}

// GenTemplates generates the JavaScript template files.
func GenTemplates() error {
	return pathx.InitTemplates(category, templates)
}

// RevertTemplate restores the given template file to the default one.
func RevertTemplate(name string) error {
	content, ok := templates[name]
	if !ok {
		return fmt.Errorf("%s: no such file name", name)
	}
	return pathx.CreateTemplate(category, name, content)
}

// Clean deletes the JavaScript template files.
func Clean() error {
	return pathx.Clean(category)
}

// Update replaces the JavaScript template files with the built-in ones.
func Update() error {
	if err := Clean(); err != nil {
		return err
	}
	return pathx.InitTemplates(category, templates)
}
