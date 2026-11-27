package workspace

import (
	"fmt"
	"slices"

	"github.com/gookit/color"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

// Run is the entry of goctl workspace. args holds the path of the config file,
// it defaults to goctl.yaml in the working directory.
func Run(args []string, opts Options) error {
	configPath := ConfigFileName
	if len(args) > 0 {
		configPath = args[0]
	}

	cfg, err := LoadConfig(configPath)
	if err != nil {
		return err
	}

	plan, errs := BuildPlan(configPath, cfg, opts)
	if len(errs) > 0 {
		return newStepError(errs)
	}

	return plan.Execute(opts)
}

// Execute runs the steps of the plan that belong to the selected categories.
func (p *Plan) Execute(opts Options) error {
	steps := p.steps(opts.Only)

	// The go.mod files are read before anything is generated,
	// so that an unreadable one stops the whole run upfront.
	goMods := make(map[string]*goMod, len(p.Modules))
	for dir, module := range p.Modules {
		goMod, err := loadGoMod(dir)
		if err != nil {
			return err
		}
		if goMod.changed(module) {
			goMods[dir] = goMod
		}
	}

	if opts.DryRun {
		for dir, module := range p.Modules {
			if goMod := goMods[dir]; goMod != nil {
				fmt.Printf("would rewrite %s: module %s -> %s\n", goMod.Path, goMod.Old, module)
			}
		}
		printSteps(steps, opts.Verbose)
		return nil
	}

	if p.DirTpl != "" {
		pathx.RegisterGoctlHome(p.DirTpl)
	}

	for dir, module := range p.Modules {
		goMod := goMods[dir]
		if goMod == nil {
			continue
		}
		if err := goMod.rewrite(module); err != nil {
			return err
		}
		fmt.Printf("rewrote %s: module %s -> %s\n", goMod.Path, goMod.Old, module)
	}

	printSteps(steps, opts.Verbose)
	for _, step := range steps {
		if err := step.Run(); err != nil {
			return fmt.Errorf("%s %s (%s): %w", step.Group, step.Title, step.Entry, err)
		}
	}

	fmt.Println(color.Green.Render(fmt.Sprintf("Done. %d steps.", len(steps))))
	return nil
}

// steps returns the steps of the selected categories, in the order they are run.
func (p *Plan) steps(only []string) []*Step {
	if len(only) == 0 {
		return p.Steps
	}

	var steps []*Step
	for _, category := range categories {
		if !slices.Contains(only, category) {
			continue
		}
		for _, step := range p.Steps {
			if step.Category == category {
				steps = append(steps, step)
			}
		}
	}
	return steps
}

func printSteps(steps []*Step, verbose bool) {
	if len(steps) == 0 {
		fmt.Println("Nothing to generate.")
		return
	}

	for _, step := range steps {
		fmt.Printf("%s %-24s %-8s %s\n", color.Blue.Render("["+step.Category+"]"),
			step.Group, step.Title, step.Entry)
		if verbose {
			fmt.Printf("  %s\n", step.Command)
		}
	}
}
