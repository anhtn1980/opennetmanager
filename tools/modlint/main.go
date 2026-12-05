// Command modlint enforces the module boundaries of the modular monolith
// (CARD-M1-03; ADR-002). The rules are described in rules.yaml.
//
// Usage:
//
//	go run ./tools/modlint [-C dir] [-rules file] [packages]
//
// Exit status: 0 no violation, 1 violations, 2 the check could not run.
package main

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("modlint", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("C", ".", "directory of the module to check")
	rulesPath := flags.String("rules", "", "rules file (default <C>/tools/modlint/rules.yaml)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *rulesPath == "" {
		*rulesPath = filepath.Join(*dir, "tools", "modlint", "rules.yaml")
	}
	patterns := flags.Args()
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}

	violations, n, err := lint(*dir, *rulesPath, patterns)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "modlint:", err)
		return 2
	}
	for _, v := range violations {
		_, _ = fmt.Fprintln(stdout, v)
	}
	if len(violations) > 0 {
		_, _ = fmt.Fprintf(stderr, "modlint: %d violation(s) in %d package(s) checked\n", len(violations), n)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "modlint: ok (%d packages)\n", n)
	return 0
}

// lint checks the packages matched by patterns and returns the violations in
// file order, with the number of packages checked.
func lint(dir, rulesPath string, patterns []string) ([]Violation, int, error) {
	rules, err := loadRules(rulesPath)
	if err != nil {
		return nil, 0, err
	}
	cfg := &packages.Config{
		Mode:       packages.NeedName | packages.NeedFiles | packages.NeedModule,
		Dir:        dir,
		BuildFlags: []string{"-tags=" + strings.Join(rules.BuildTags, ",")},
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return nil, 0, err
	}
	if len(pkgs) == 0 {
		return nil, 0, fmt.Errorf("no packages match %s", strings.Join(patterns, " "))
	}

	var violations []Violation
	for _, pkg := range pkgs {
		var loadErrs []error
		for _, e := range pkg.Errors {
			loadErrs = append(loadErrs, e)
		}
		if err := errors.Join(loadErrs...); err != nil {
			return nil, 0, fmt.Errorf("load %s: %w", pkg.PkgPath, err)
		}
		if pkg.Module == nil || !pkg.Module.Main {
			return nil, 0, fmt.Errorf("%s is not a package of the module in %s", pkg.PkgPath, dir)
		}
		found, err := checkPackage(rules, pkg.Module.Path, pkg.Module.Dir, pkg.PkgPath)
		if err != nil {
			return nil, 0, err
		}
		violations = append(violations, found...)
	}
	slices.SortFunc(violations, func(a, b Violation) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Rule, b.Rule))
	})
	return violations, len(pkgs), nil
}

// checkPackage reads the imports of every Go file in the package directory,
// tests and files excluded by build constraints included: a boundary holds for
// all code, not only for the build of the machine that runs the lint.
func checkPackage(rules *Rules, modPath, modDir, pkgPath string) ([]Violation, error) {
	rel, ok := localDir(modPath, pkgPath)
	if !ok {
		return nil, fmt.Errorf("package %s is outside module %s", pkgPath, modPath)
	}
	abs := filepath.Join(modDir, filepath.FromSlash(rel))
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	var violations []Violation
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		// The go command ignores files that start with "." or "_".
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(abs, name), nil, parser.ImportsOnly)
		if err != nil {
			return nil, err
		}
		for _, spec := range file.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return nil, err
			}
			local, _ := localDir(modPath, imp)
			for _, v := range rules.check(rel, imp, local) {
				v.File = strings.TrimPrefix(rel+"/"+name, "./")
				v.Line = fset.Position(spec.Pos()).Line
				violations = append(violations, v)
			}
		}
	}
	return violations, nil
}

// localDir returns the module-relative directory of an import path ("." for the
// module root package) and whether the path belongs to the module.
func localDir(modPath, imp string) (string, bool) {
	if imp == modPath {
		return ".", true
	}
	return strings.CutPrefix(imp, modPath+"/")
}
