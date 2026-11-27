package tsgen

import (
	"errors"
	"fmt"

	"github.com/gookit/color"
	"github.com/spf13/cobra"
	"github.com/zeromicro/go-zero/tools/goctl/api/parser"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

var (
	// VarStringDir describes a directory.
	VarStringDir string
	// VarStringAPI describes an API file.
	VarStringAPI string
	// VarStringWebAPI describes a web API file.
	VarStringWebAPI string
	// VarStringCaller describes a caller.
	VarStringCaller string
	// VarBoolUnWrap describes whether wrap or not.
	VarBoolUnWrap bool
)

// TsCommand provides the entry to generate typescript codes
func TsCommand(_ *cobra.Command, _ []string) error {
	if len(VarStringAPI) == 0 {
		return errors.New("missing -api")
	}

	if len(VarStringDir) == 0 {
		return errors.New("missing -dir")
	}

	return Gen(VarStringAPI, VarStringDir, VarStringCaller, VarBoolUnWrap)
}

// Gen generates the typescript code of apiFile into dir.
// caller is the name the request wrapper is imported as.
func Gen(apiFile, dir, caller string, unwrapAPI bool) error {
	webAPI := VarStringWebAPI
	if len(webAPI) == 0 {
		webAPI = "."
	}

	api, err := parser.Parse(apiFile)
	if err != nil {
		fmt.Println(color.Red.Render("Failed"))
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
	if err := genHandler(dir, webAPI, caller, api, unwrapAPI); err != nil {
		return err
	}
	if err := genComponents(dir, api); err != nil {
		return err
	}

	fmt.Println(color.Green.Render("Done."))
	return nil
}
