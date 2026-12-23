package testrunner

import (
	"bufio"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/internal/json"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

type record struct{ strings.Builder }

func (r *record) field(name, value string) {
	fmt.Fprintf(&r.Builder, "@field %s %d\n", name, len(value))
	r.WriteString(value)
	r.WriteByte('\n')
}

func (r *record) json(name string, value any) {
	b, err := json.Marshal(value, json.Deterministic(true))
	must(err)
	r.field(name, string(b))
}

type pack struct {
	mu      sync.Mutex
	entries map[string]string
	counts  map[string]int
}

var output = pack{entries: make(map[string]string), counts: make(map[string]int)}

func (p *pack) add(key, value string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.entries[key]; ok {
		panic("duplicate " + key)
	}
	p.entries[key] = value
}

func (p *pack) count(kind string) {
	p.mu.Lock()
	p.counts[kind]++
	p.mu.Unlock()
}

// Offsets relative to the first byte after the index avoid a sizing pass.
func (p *pack) write(path string) {
	keys := slices.Sorted(maps.Keys(p.entries))
	var index strings.Builder
	offset := 0
	for _, key := range keys {
		size := len(p.entries[key])
		if strings.ContainsAny(key, "\r\n\t") {
			panic("invalid index key " + key)
		}
		fmt.Fprintf(&index, "%s\t%d\t%d\n", key, offset, size)
		offset += size
	}
	var header record
	header.field("stage", stage)
	header.field("index", index.String())
	must(os.MkdirAll(filepath.Dir(path), 0755))
	f, err := os.CreateTemp(filepath.Dir(path), ".oracle-*")
	must(err)
	defer os.Remove(f.Name())
	defer f.Close()
	w := bufio.NewWriter(f)
	w.WriteString(header.String())
	for _, key := range keys {
		w.WriteString(p.entries[key])
	}
	must(w.Flush())
	must(f.Close())
	must(os.Rename(f.Name(), path))
	fmt.Fprintf(os.Stderr, "%s %d bytes", path, header.Len()+offset)
	for _, k := range slices.Sorted(maps.Keys(p.counts)) {
		fmt.Fprintf(os.Stderr, " %s=%d", k, p.counts[k])
	}
	fmt.Fprintln(os.Stderr)
}
