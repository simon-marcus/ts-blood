// Overlay for Go's module: `LISTING [symbols]`, see main.blood.
package main

import (
	"os"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/checker"
)

func main() {
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	checker.DumpTexts(strings.Split(strings.TrimSpace(string(data)), "\n"), os.Args[2] == "symbols")
}
