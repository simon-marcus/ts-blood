#!/usr/bin/env python3
"""Print an optional patch for measuring compiler phases, workers and checker calls.

From a clean checkout, run
  python3 tools/checkprofile/probe.py > out/probe.patch
  git apply out/probe.patch
  blood build --symbols tsc.main -o out/measured
  git apply -R out/probe.patch

Run measured with normal options to report phase deltas and batch intervals on stderr.
With --serial, checker batches run in order, preserving their assignment. This is
necessary because hardware counters cannot be called by a worker. In that build
TSB_PROBE=resolve_call selects one inclusive counter scope. Only the outermost entry
counts. Use BLOOD_THREADS=1 for these runs on Darwin (process counters), and check
worker intervals for overlap. Subtract the empty span per call. On Linux counters
are per thread, so phase totals exclude work off the calling thread. Missing PMU
events stay None. This modifies no source files unless the patch is applied.
"""
import difflib
from pathlib import Path
import re
import sys

serial = sys.argv[1:] == ["--serial"]
if sys.argv[1:] and not serial:
    sys.exit("usage: probe.py [--serial]")
sources = {}


def edit(name, pattern, replacement):
    source = sources.setdefault(name, Path(name).read_text())
    if source.count(pattern) != 1:
        raise ValueError(f"expected one occurrence of {pattern!r} in {name}")
    sources[name] = source.replace(pattern, replacement)


def after(name, pattern, extra):
    edit(name, pattern, pattern + extra)


def before(name, pattern, extra):
    edit(name, pattern, extra + pattern)


scopes = {
    "calls": "resolve_call",
    "relations": "check_type_related_to_ex",
    "inference": "infer_types",
    "instantiation": "instantiate_type_with_alias",
    "flow": "get_flow_type_of_reference_ex",
    "name_resolver": "resolve_name",
    "symbol_types": "get_type_of_symbol",
    "diagnostics": "get_diagnostics",
}
after("cmd/tsc/main.blood", '["FORCE_COLOR",', '"TSB_PROBE",')
after("check/core/checker.blood", "pub struct Checker {", """
    pub probe: Probe = Probe {}""")
after("check/core/checker.blood", "namespace check", """

pub struct Probe {
    pub selected: u32 = 0
    pub started: u64 = 0
    pub finished: u64 = 0
    pub bytes: u64 = 0
    pub copies: u64 = 0
    pub files: u64 = 0
    pub calls: u64 = 0
    pub instructions: u64 = 0
    pub cycles: u64 = 0
    pub active: bool = false
    pub start: std.perf.HwSample = std.perf.HwSample.empty()
}

fn Probe.stamp() -> std.perf.HwSample {
    let hw = std.perf.HwCounters.open()
    let result = hw.read()
    std.perf.HwCounters.close(move hw)
    result
}

pub fn Probe.enter(mut q: Probe) {
    q.calls += 1
    q.active = true
    q.start = Probe.stamp()
}

pub fn Probe.leave(mut q: Probe, enabled: bool) {
    if !enabled { return }
    let change = Probe.stamp().diff(q.start)
    q.active = false
    q.instructions += (change.instructions ?? 0)
    q.cycles += (change.cycles ?? 0)
}
""")
if not serial:
    scopes.clear()
for key, (module, function) in enumerate(scopes.items(), 1):
    path = f"check/{module}.blood"
    signature = re.search(rf"pub fn Checker\.{function}\(mut c: Checker, .*? \{{\n", Path(path).read_text())
    after(path, signature[0], f"""    let measuring = c.probe.selected == {key} && !c.probe.active
    if measuring {{ c.probe.enter() }}
    defer c.probe.leave(measuring)
""")

after("program/check.blood", "std.tasks.par_for_chunks_mut(mut groups, 1) { _, mut chunk =>", """
        chunk[0].worker.probe.started = std.perf.now_ns()
        let allocated = std.perf.heap_bytes()
        let copied = std.perf.buffer_copies()""")
after("program/check.blood", "chunk[0].results.push(move result)\n        }", """
        chunk[0].worker.probe.finished = std.perf.now_ns()
        chunk[0].worker.probe.bytes = std.perf.heap_bytes() - allocated
        chunk[0].worker.probe.copies = std.perf.buffer_copies() - copied
        chunk[0].worker.probe.files = chunk[0].indices.len()""")
after("program/model.blood", "pub freeze_ns: u64 = 0", """
    pub discover_hw: std.perf.HwSample = std.perf.HwSample.empty()
    pub collect_hw: std.perf.HwSample = std.perf.HwSample.empty()
    pub freeze_hw: std.perf.HwSample = std.perf.HwSample.empty()""")
loader = "program/filesparser.blood"
before(loader, "    let (workers,roots,issues) = process_files", """    let hw = std.perf.HwCounters.open()
    let h0 = hw.read()
""")
after(loader, "let (workers,roots,issues) = process_files(host,cache,cfg,r)", """
    let h1 = hw.read()""")
before(loader, "    let syntax = ast.Program.freeze(move files)", """    let h2 = hw.read()
""")
after(loader, "graph.freeze_ns = std.perf.now_ns() - start", """
    graph.freeze_hw = hw.read().diff(h2)
    graph.discover_hw = h1.diff(h0)
    graph.collect_hw = h2.diff(h1)
    std.perf.HwCounters.close(move hw)""")
cli = "cli/compile.blood"
after(cli, "let times = CompileTimes { config_ns }", """
    let hw = std.perf.HwCounters.open()
    let h0 = hw.read()""")
after(cli, "times.parse_ns = std.perf.now_ns() - start", """
    let h1 = hw.read()
    sys.errors.push_str("load ${std.text.show(h1.diff(h0))}\\n")
    sys.errors.push_str("discover ${std.text.show(p.graph.discover_hw)}\\n")
    sys.errors.push_str("collect ${std.text.show(p.graph.collect_hw)}\\n")
    sys.errors.push_str("freeze ${std.text.show(p.graph.freeze_hw)} ns=${p.graph.freeze_ns}\\n")""")
after(cli, "let bind_start = std.perf.now_ns()", """
        let h2 = hw.read()""")
after(cli, "times.bind_ns = std.perf.now_ns() - bind_start", """
            sys.errors.push_str("init ${std.text.show(hw.read().diff(h2))}\\n")""")
cases = "\n".join(f'                    "{name}" => {i},' for i, name in enumerate(scopes.values(), 1))
before(cli, "                let check_start = std.perf.now_ns()", """                let selection = sys.env_value("TSB_PROBE")
                let selected: u32 = match selection {
""" + cases + """
                    _ => 0
                }
                if selected != 0 {
                    let empty = check.Probe {}
                    for _ in 0..4096 { empty.enter(); empty.leave(true) }
                    sys.errors.push_str("calibration ${empty.calls} ${empty.instructions} ${empty.cycles}\\n")
                }
                for worker in mut workers { worker.probe.selected = selected }
                let h3 = hw.read()
""")
after(cli, "times.check_ns = std.perf.now_ns() - check_start", """
                sys.errors.push_str("check ${std.text.show(hw.read().diff(h3))} ns=${times.check_ns}\\n")
                for c in workers {
                    let q = c.probe
                    sys.errors.push_str("worker ${q.started} ${q.finished} ${q.files} ${q.bytes} ${q.copies} ${c.type_count()} ${c.total_instantiation_count}\\n")
                    sys.errors.push_str("probe $selection ${q.calls} ${q.instructions} ${q.cycles}\\n")
                }""")
before(cli, "    let ids = ds.collect", """    std.perf.HwCounters.close(move hw)
""")

if serial:
    path = "program/check.blood"
    edit(path, "std.tasks.par_map(indices) { _ => check.Checker.new(p.syntax, cfg.check_options(), p.check_host(cfg)) }",
         "[check.Checker.new(p.syntax, cfg.check_options(), p.check_host(cfg)) for _ in indices]")
    edit(path, "std.tasks.par_for_chunks_mut(mut workers, 1) { _, mut chunk => chunk[0].produce_deferred_diagnostics(p.syntax) }",
         "for worker in mut workers { worker.produce_deferred_diagnostics(p.syntax) }")
    for path in ("program/check.blood", "program/emitter.blood"):
        src = sources.get(path, Path(path).read_text())
        block = re.search(r"std.tasks.par_for_chunks_mut\(mut groups, 1\).*?\n    }", src, re.S)[0]
        serial_block = "for group in mut groups {" + block.split("=>", 1)[1].replace("chunk[0]", "group")
        edit(path, block, serial_block)

for name, contents in sources.items():
    sys.stdout.writelines(difflib.unified_diff(
        Path(name).read_text().splitlines(True), contents.splitlines(True),
        fromfile="a/" + name, tofile="b/" + name))
