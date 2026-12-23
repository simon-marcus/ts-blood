// Reference for the Blood probe. Keep config parsing and input I/O outside
// the timer, and use batch mode for the byte comparison before timing.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/module"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/cachedvfs"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/osvfs"
)

type host struct {
	fs  vfs.FS
	dir tspath.RootedDirectoryPath
}

func (h host) FS() vfs.FS                                      { return h.fs }
func (h host) GetCurrentDirectory() tspath.RootedDirectoryPath { return h.dir }

func resolve(r *module.DefaultResolver, line string) *module.ResolvedModule {
	parts := strings.Split(line, "\t")
	mode := core.ModuleKindESNext
	switch parts[2] {
	case "none":
		mode = core.ModuleKindNone
	case "cjs":
		mode = core.ModuleKindCommonJS
	}
	m, _, err := r.ResolveModuleName(parts[0], tspath.RootedFilePathFromAbsolute(parts[1]), mode, nil)
	if err != nil {
		panic(err)
	}
	return m
}

func main() {
	if len(os.Args) != 3 || (os.Args[1] != "bench" && os.Args[1] != "batch") {
		panic("usage: go-resolve bench|batch TSCONFIG < IMPORTS")
	}
	config, err := filepath.Abs(os.Args[2])
	if err != nil {
		panic(err)
	}
	cfg, diagnostics := tsoptions.GetParsedCommandLineOfConfigFile(tspath.RootedFilePathFromAbsolute(config), &core.CompilerOptions{}, nil, tsoptions.NewDefaultParseConfigHost(osvfs.FS()), nil)
	if cfg == nil {
		panic(fmt.Sprint(diagnostics))
	}
	r := module.NewResolver(module.ResolverOptions{Host: host{cachedvfs.From(osvfs.FS()), cfg.BaseDirectory()}, CompilerOptions: cfg.CompilerOptions()})
	var lines []string
	s := bufio.NewScanner(os.Stdin)
	s.Buffer(nil, 16<<20)
	for s.Scan() {
		lines = append(lines, s.Text())
	}
	if err := s.Err(); err != nil {
		panic(err)
	}
	if os.Args[1] == "batch" {
		out := bufio.NewWriter(os.Stdout)
		for _, line := range lines {
			m := resolve(r, line)
			if !m.IsResolved() {
				fmt.Fprintln(out, "U")
				continue
			}
			id := ""
			if m.PackageId.Name != "" {
				id = m.PackageId.String()
			}
			fmt.Fprintf(out, "R\t%s\t%s\t%s\t%s\n", m.ResolvedFileName, m.OriginalPath, m.Extension, id)
		}
		if err := out.Flush(); err != nil {
			panic(err)
		}
		return
	}
	n := runtime.GOMAXPROCS(0)
	sums := make([]int, n)
	var wg sync.WaitGroup
	start := time.Now()
	for i := range n {
		wg.Go(func() {
			sum := 0
			for _, line := range lines[i*len(lines)/n : (i+1)*len(lines)/n] {
				m := resolve(r, line)
				sum++
				if m.IsResolved() {
					sum += len(m.ResolvedFileName)
				}
			}
			sums[i] = sum
		})
	}
	wg.Wait()
	elapsed := time.Since(start)
	total := 0
	for _, sum := range sums {
		total += sum
	}
	fmt.Printf("lines=%d ns=%d total=%d\n", len(lines), elapsed.Nanoseconds(), total)
}
