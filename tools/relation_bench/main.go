// Overlay for Go's module: `LIB FILES [errors]`, see main.blood.
package main

import (
	"os"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/checker"
)

func main() {
	data, err := os.ReadFile(os.Args[2])
	if err != nil {
		panic(err)
	}
	checker.DumpRelations(os.Args[1], strings.Fields(string(data)), os.Args[3] == "errors")
}
