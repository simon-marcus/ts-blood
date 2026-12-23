"""Observe symbol allocations in the pinned Go compiler without changing its IDs."""
import json
from pathlib import Path
import sys

go, work = map(Path, sys.argv[1:])
here = Path(__file__).resolve().parent
files = {
    go / "internal/checker/zz_dump.go": here / "go_types.go",
    go / "internal/checker/zz_globals.go": here / "go_globals.go",
    go / "internal/checker/zz_reads.go": here / "reads.go",
    go / "internal/checker/zz_deep.go": here / "go_deep.go",
    go / "internal/binder/zz_symbol_ids.go": here / "go_symbol_ids.go",
    go / "zz_checkbench/main.go": here / "go_main.go",
}


def observe(package, edits):
    source = go / "internal" / package / (package + ".go")
    text = source.read_text()
    for line, replacement in edits:
        if text.count(line) != 1:
            raise ValueError(f"expected one {line!r} in {source}")
        text = text.replace(line, replacement)
    target = work / source.name
    target.write_text(text)
    files[source] = target


observe("binder", [
    ("result := b.symbolWithDataArena.New().Initialize()",
     "result := b.symbolWithDataArena.New().Initialize()\n\tif CheckbenchBound != nil { CheckbenchBound(result) }"),
    ("func GetSymbolNameForPrivateIdentifier(", "func originalPrivateName("),
])
observe("checker", [
    ("result := c.symbolWithDataArena.New().Initialize()",
     "result := c.symbolWithDataArena.New().Initialize()\n\tobserveCheckerSymbol(result, c.SymbolCount)"),
    ("result := c.symbolArena.New()",
     "result := c.symbolArena.New()\n\tobserveCheckerSymbol(result, c.SymbolCount)"),
    ("data := &UniqueESSymbolType{}", "observeUniqueName(name, symbol)\n\tdata := &UniqueESSymbolType{}"),
])
(work / "overlay.json").write_text(json.dumps({"Replace": {str(k): str(v) for k, v in files.items()}}))
