package testrunner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/osvfs"
)

func project(configFile, prefix string) {
	abs, err := filepath.Abs(configFile)
	must(err)
	fs := bundled.WrapFS(osvfs.FS())
	options := &core.CompilerOptions{NoCheck: core.TSTrue, NoEmit: core.TSTrue, Incremental: core.TSFalse}
	cfg, errors := tsoptions.GetParsedCommandLineOfConfigFile(tspath.RootedFilePathFromAbsolute(abs), options, nil, tsoptions.NewDefaultParseConfigHost(fs), nil)
	if cfg == nil {
		panic(fmt.Sprint(errors))
	}
	host := compiler.NewCompilerHost(fs, bundled.LibPath(), nil, nil, nil)
	var opts compiler.ProgramOptions
	opts.Config, opts.Host = cfg, host
	p, err := compiler.NewProgram(context.Background(), opts)
	must(err)
	var input, expected record
	input.field("name", abs)
	input.field("suite", "disk")
	input.field("cwd", cfg.BaseDirectory().AsString())
	input.field("base", cfg.BaseDirectory().AsString())
	input.field("caseSensitive", strconv.FormatBool(cfg.CaseSensitivity() == tspath.CaseSensitive))
	input.json("roots", cfg.FileNames())
	input.json("options", cfg.CompilerOptions())
	dumpProgram(&expected, p)
	must(os.WriteFile(prefix+".input", []byte(input.String()), 0600))
	must(os.WriteFile(prefix+".expected", []byte(expected.String()), 0600))
	fmt.Printf("Go files=%d roots=%d\n", len(p.GetSourceFiles()), len(cfg.FileNames()))
}
