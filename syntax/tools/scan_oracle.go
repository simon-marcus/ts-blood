package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
)

func writeField(w *bytes.Buffer, name string, val []byte) {
	fmt.Fprintf(w, "@field %s %d\n", name, len(val))
	w.Write(val)
	w.WriteByte('\n')
}

func kindName(k ast.Kind) string { return strings.TrimPrefix(k.String(), "Kind") }

func parseField(b []byte, pos int) (name, val []byte, next int, ok bool) {
	if pos >= len(b) {
		return nil, nil, pos, false
	}
	if !bytes.HasPrefix(b[pos:], []byte("@field ")) {
		panic(fmt.Sprintf("bad field at %d", pos))
	}
	ns := pos + 7
	sp := bytes.IndexByte(b[ns:], ' ')
	if sp < 0 {
		panic("missing space")
	}
	name = b[ns : ns+sp]
	ls := ns + sp + 1
	nl := bytes.IndexByte(b[ls:], '\n')
	if nl < 0 {
		panic("missing nl")
	}
	vlen, err := strconv.Atoi(string(b[ls : ls+nl]))
	if err != nil {
		panic(err)
	}
	vs := ls + nl + 1
	ve := vs + vlen
	if ve >= len(b) || b[ve] != '\n' {
		panic("bad framing")
	}
	return name, b[vs:ve], ve + 1, true
}

func scanToRecord(path, scriptKind, text []byte) []byte {
	var rec bytes.Buffer
	writeField(&rec, "path", path)
	writeField(&rec, "scriptKind", scriptKind)
	writeField(&rec, "text", text)

	s := scanner.NewScanner()
	switch string(scriptKind) {
	case "JS", "JSX", "TSX", "JSON":
		s.SetLanguageVariant(core.LanguageVariantJSX)
	}
	s.SetText(string(text))
	var line bytes.Buffer
	for {
		s.ResetTokenState(s.TokenEnd())
		k := s.Scan()
		line.Reset()
		fmt.Fprintf(&line, "%s %d %d %d\n%s", kindName(k), s.TokenStart(), s.TokenEnd(), s.TokenFlags(), s.TokenValue())
		writeField(&rec, "token", line.Bytes())
		if k == ast.KindEndOfFile {
			break
		}
	}
	var wrapped bytes.Buffer
	writeField(&wrapped, "file", rec.Bytes())
	return wrapped.Bytes()
}

func runPack(packPath string) {
	raw, err := os.ReadFile(packPath)
	if err != nil {
		panic(err)
	}
	_, _, pos, ok := parseField(raw, 0) // stage
	if !ok {
		panic("no stage")
	}
	name, idxBytes, dataBase, ok := parseField(raw, pos) // index
	if !ok || string(name) != "index" {
		panic("no index")
	}
	type entry struct {
		off  int
		size int
	}
	var files []entry
	for _, line := range bytes.Split(idxBytes, []byte{'\n'}) {
		if !bytes.HasPrefix(line, []byte("file ")) {
			continue
		}
		parts := bytes.Split(line, []byte{'\t'})
		off, _ := strconv.Atoi(string(parts[1]))
		sz, _ := strconv.Atoi(string(parts[2]))
		files = append(files, entry{off: dataBase + off, size: sz})
	}
	fmt.Fprintf(os.Stderr, "scan_oracle: scanning %d distinct files from %s\n", len(files), packPath)

	out := bufio.NewWriterSize(os.Stdout, 4<<20)
	defer out.Flush()

	batchSize := runtime.GOMAXPROCS(0) * 4
	for start := 0; start < len(files); start += batchSize {
		end := min(start+batchSize, len(files))
		results := make([][]byte, end-start)
		var wg sync.WaitGroup
		for i := start; i < end; i++ {
			idx := i - start
			e := files[i]
			wg.Add(1)
			go func() {
				defer wg.Done()
				rec := raw[e.off : e.off+e.size]
				var pPath, pKind, pText []byte
				p := 0
				for p < len(rec) {
					fn, fv, np, fok := parseField(rec, p)
					if !fok {
						break
					}
					p = np
					switch string(fn) {
					case "path":
						pPath = fv
					case "scriptKind":
						pKind = fv
					case "text":
						pText = fv
						p = len(rec)
					}
				}
				results[idx] = scanToRecord(pPath, pKind, pText)
			}()
		}
		wg.Wait()
		for _, r := range results {
			if _, err := out.Write(r); err != nil {
				panic(err)
			}
		}
	}
}

func scanAllGo(s *scanner.Scanner, text string, variant core.LanguageVariant) (int, uint64) {
	s.Reset()
	s.SetLanguageVariant(variant)
	s.SetText(text)
	var braceStack []uint32
	toks := 0
	var acc uint64
	for {
		k := s.Scan()
		switch k {
		case ast.KindTemplateHead:
			braceStack = append(braceStack, 0)
		case ast.KindOpenBraceToken:
			if len(braceStack) > 0 {
				braceStack[len(braceStack)-1]++
			}
		case ast.KindCloseBraceToken:
			if len(braceStack) > 0 {
				top := len(braceStack) - 1
				if braceStack[top] == 0 {
					k = s.ReScanTemplateToken(false)
					if k == ast.KindTemplateTail {
						braceStack = braceStack[:top]
					}
				} else {
					braceStack[top]--
				}
			}
		}
		toks++
		acc += uint64(k)
		if k == ast.KindEndOfFile {
			break
		}
	}
	return toks, acc
}

func runBench(paths []string, iters int) {
	s := scanner.NewScanner()
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
		text := string(raw)
		variant := core.LanguageVariantStandard
		if strings.HasSuffix(path, ".tsx") || strings.HasSuffix(path, ".jsx") || strings.HasSuffix(path, ".js") || strings.HasSuffix(path, ".json") {
			variant = core.LanguageVariantJSX
		}
		// Warmup
		toksPerRun, _ := scanAllGo(s, text, variant)
		t0 := time.Now()
		var acc uint64
		for range iters {
			_, a := scanAllGo(s, text, variant)
			acc += a
		}
		elapsed := time.Since(t0)
		if acc == 0 {
			fmt.Println("zero")
		}
		totalBytes := float64(len(text)) * float64(iters)
		totalToks := float64(toksPerRun) * float64(iters)
		mbPerS := (totalBytes / 1e6) / elapsed.Seconds()
		nsPerTok := float64(elapsed.Nanoseconds()) / totalToks
		fmt.Printf("go bench %s: bytes=%d tokens=%d iters=%d elapsed_ms=%.2f MB/s=%.2f ns/tok=%.2f\n",
			path, len(text), toksPerRun, iters, float64(elapsed.Nanoseconds())/1e6, mbPerS, nsPerTok)
	}
}

func runFiles(paths []string) {
	out := bufio.NewWriterSize(os.Stdout, 4<<20)
	defer out.Flush()
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
		sk := "TS"
		switch {
		case strings.HasSuffix(path, ".tsx"):
			sk = "TSX"
		case strings.HasSuffix(path, ".jsx"):
			sk = "JSX"
		case strings.HasSuffix(path, ".js"), strings.HasSuffix(path, ".mjs"), strings.HasSuffix(path, ".cjs"):
			sk = "JS"
		case strings.HasSuffix(path, ".json"):
			sk = "JSON"
		}
		if _, err := out.Write(scanToRecord([]byte(path), []byte(sk), raw)); err != nil {
			panic(err)
		}
	}
}

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: scan_oracle pack PACK | files FILE... | bench [--iters N] FILE...")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "pack":
		runPack(os.Args[2])
	case "files":
		runFiles(os.Args[2:])
	case "bench":
		iters := 50
		args := os.Args[2:]
		if len(args) >= 2 && args[0] == "--iters" {
			iters, _ = strconv.Atoi(args[1])
			args = args[2:]
		}
		runBench(args, iters)
	default:
		fmt.Fprintln(os.Stderr, "unknown command")
		os.Exit(2)
	}
}
