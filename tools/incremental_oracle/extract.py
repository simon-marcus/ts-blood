"""Extract canonical build-info texts and readable baselines from the reference baselines.

Every `//// [path] kind` section whose content starts with a JSON value and whose path ends in
`.tsbuildinfo` or `.tsbuildinfo.readable.baseline.txt` is decoded. Sections are kept only when the
nearest enclosing top-level block marker is `Output::` (not an initial `Input::` or an `Edit [i]::`
command, whose file contents are hand-authored test fixtures rather than compiler output).
"""
from pathlib import Path
import hashlib
import json
import re
import sys

ROOT = Path(".ref/typescript/tsc/testdata/baselines/reference")
OUT = Path("out/incremental")

HEADER = re.compile(r"(?m)^//// \[([^\n]*?)\] ([^\n]*)\n")
MARKER = re.compile(r"(?m)^(Input::|Output::|Edit \[[^\]]*\]::)")
DEC = json.JSONDecoder()


def blocks(text):
    """Yields (header_path, content) for JSON-valued build-info/readable sections in order."""
    lines = text.splitlines(keepends=True)
    offsets = []
    at = 0
    for line in lines:
        offsets.append(at)
        at += len(line)
    markers = [(m.start(), m.group(1)) for m in MARKER.finditer(text)]
    mi = 0
    for m in HEADER.finditer(text):
        path = m.group(1)
        if not (path.endswith(".tsbuildinfo") or path.endswith(".tsbuildinfo.readable.baseline.txt")):
            continue
        while mi < len(markers) and markers[mi][0] < m.start():
            mi += 1
        marker = markers[mi - 1][1] if mi > 0 else ""
        if not marker.startswith("Output::"):
            continue
        rest = text[m.end():]
        stripped = rest.lstrip()
        lead = len(rest) - len(stripped)
        try:
            _, used = DEC.raw_decode(stripped)
        except Exception:
            continue
        yield path, stripped[:used]


def main():
    compact = {}
    readable = {}
    pairs = {}
    total = 0
    for p in sorted(ROOT.rglob("*.js")):
        try:
            text = p.read_text()
        except UnicodeDecodeError:
            continue
        rel = str(p.relative_to(ROOT))
        # Output blocks in order; collect readable by base path within each `Output::` block.
        # Using the same marker boundary as blocks(): group by the nearest preceding Output:: header.
        current = {}
        outputs = []
        for path, content in blocks(text):
            if path.endswith(".readable.baseline.txt"):
                current[path[:-len(".readable.baseline.txt")]] = content
            else:
                # Flush any complete pairs observed between buildinfo writes.
                base = path[:-len(".tsbuildinfo")]
                current.setdefault("__order", []).append((path, content))
        # Pair each compact write with the next readable for the same base in baseline order.
        # Re-read sections with positions for ordering.
        sections = []
        markers = [(m.start(), m.group(1)) for m in MARKER.finditer(text)]
        mi = 0
        for m in HEADER.finditer(text):
            path = m.group(1)
            if not (path.endswith(".tsbuildinfo") or path.endswith(".tsbuildinfo.readable.baseline.txt")):
                continue
            while mi < len(markers) and markers[mi][0] < m.start():
                mi += 1
            if mi == 0 or not markers[mi - 1][1].startswith("Output::"):
                continue
            rest = text[m.end():]
            stripped = rest.lstrip()
            try:
                _, used = DEC.raw_decode(stripped)
            except Exception:
                continue
            sections.append((path, stripped[:used]))
        pending_compact = {}
        for path, content in sections:
            if path.endswith(".readable.baseline.txt"):
                base = path[:-len(".readable.baseline.txt")]
                if base in pending_compact:
                    c = pending_compact.pop(base)
                    pairs.setdefault(hashlib.sha256(c.encode()).hexdigest()[:16], (rel, path, c, content))
                    readable.setdefault(hashlib.sha256(content.encode()).hexdigest()[:16], (rel, path, content))
            else:
                compact.setdefault(hashlib.sha256(content.encode()).hexdigest()[:16], (rel, path, content))
                pending_compact[path] = content
                total += 1
    corpus = OUT / "corpus_out"
    corpus.mkdir(parents=True, exist_ok=True)
    for f in corpus.iterdir():
        f.unlink()
    for h, (src, path, content) in compact.items():
        (corpus / f"{h}.json").write_text(content)
        (corpus / f"{h}.meta").write_text(f"{src}\n{path}\n")
    rp = OUT / "readable_pairs"
    rp.mkdir(parents=True, exist_ok=True)
    for f in rp.iterdir():
        f.unlink()
    for h, (src, base, compact_text, readable_text) in pairs.items():
        (rp / f"{h}.buildinfo").write_text(compact_text)
        (rp / f"{h}.readable").write_text(readable_text)
        (rp / f"{h}.meta").write_text(f"{src}\n{base}\n")
    print(f"output build infos: {total} writes, {len(compact)} unique; readable unique: {len(readable)}; pairs: {len(pairs)}")


if __name__ == "__main__":
    main()
