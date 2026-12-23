"""Render the extra clean-vs-incremental diagnostic comparison in tsctests."""
import difflib
import re
import struct


def clean_steps(data):
    # Decode the input record only. Preserve the exact binary spelling of each
    # file and the argument vector, including flags that change between edits.
    off = 0

    def number():
        nonlocal off
        n, = struct.unpack_from('<I', data, off)
        off += 4
        return n

    def string():
        nonlocal off
        n = number()
        off += n
        return data[off - n:off]

    for _ in range(3):
        string()
    off += 12
    for _ in range(number()):
        string()
        string()
    header = data[:off] + struct.pack('<III', 1, 0, 0)
    files = {}
    for idx in range(number()):
        string()
        reason = string()
        start = off
        for _ in range(number()):
            string()
        args = data[start:off]
        for _ in range(number()):
            start = off
            path, kind = string(), string()
            if kind != b'lib':
                string()
            if kind:
                files[path] = data[start:off]
            else:
                files.pop(path, None)
        if reason:
            yield idx, reason, header + args + struct.pack('<I', len(files)) + b''.join(files.values())
    assert off == len(data)


def diagnostics(chunk):
    # Status reports are omitted from the secondary comparison in TestSys.
    # The primary baseline keeps the full reports and every emitted byte.
    text = chunk.partition(b'\nOutput::\n')[2]
    text = re.split(rb'(?m)^//// \[|^Watch Registrations::|^SemanticDiagnostics::', text, 1)[0]
    # A snapshot starts with the first file record. Without one, the
    # runner appends a separator before registrations or end-of-step.
    if b'HH:MM:SS AM' in text or text.endswith(b'\n\n\n'):
        text = text.removesuffix(b'\n')
    lines = []
    status = False
    for line in text.splitlines(keepends=True):
        if b'HH:MM:SS AM' in line:
            status = True
            continue
        if status and (line.startswith(b'    * ') or not line.strip()):
            if not line.strip():
                status = False
            continue
        status = False
        if not line.startswith(b'TSFILE: '):
            lines.append(line.rstrip(b'\n'))
    return lines


def comparison(cold, incremental):
    a, b = diagnostics(cold), diagnostics(incremental)
    if a == b:
        return b''
    lines = difflib.diff_bytes(difflib.unified_diff, a, b, b'nonIncremental.output.txt',
                              b'incremental.output.txt', lineterm=b'')
    result = []
    for line in lines:
        if line.startswith(b'@@ '):
            line = re.sub(rb'([+-][0-9]+)(?= )', rb'\1,1', line)
        result.append(line if line != b' ' else b'')
    return b'\n'.join(result)


def append_comparisons(data, actual, compile_clean):
    chunks = actual.split(b'\n\nEdit [')
    for idx, reason, inputs in clean_steps(data):
        if idx >= len(chunks):
            break
        diff = comparison(compile_clean(inputs), chunks[idx])
        chunks[idx] += b'\n\nDiff:: ' + reason + b'\n' + diff
    return b'\n\nEdit ['.join(chunks)
