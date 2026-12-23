// Overlay for Go's module: see compare.sh.
package main

import (
	"os"

	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
)

func main() {
	options := &core.CompilerOptions{}
	if len(os.Args) > 1 && os.Args[1] == "loose" {
		options.Strict = core.TSFalse
	}
	if len(os.Args) > 1 && os.Args[1] == "exact" {
		options.ExactOptionalPropertyTypes = core.TSTrue
	}
	if len(os.Args) > 1 && os.Args[1] == "bench" {
		checker.BenchReads(options)
		return
	}
	if len(os.Args) > 2 {
		checker.DumpGlobals(os.Args[1], os.Args[2:])
		return
	}
	checker.DumpTypes(options)
}
