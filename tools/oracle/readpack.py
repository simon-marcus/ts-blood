#!/usr/bin/env python3
"""List cases or extract a single field as raw bytes."""
import argparse
import io
import sys


def fields(stream):
    while line := stream.readline():
        tag, name, size = line.rstrip(b"\n").split(b" ")
        if tag != b"@field" or not size.isdigit():
            raise ValueError(f"invalid header {line!r}")
        value = stream.read(int(size))
        if len(value) != int(size) or stream.read(1) != b"\n":
            raise ValueError(f"truncated field {name!r}")
        yield name.decode("ascii"), value


class Pack:
    def __init__(self, stream):
        self.stream = stream
        header = fields(stream)
        stage, self.stage = next(header)
        index, data = next(header)
        if (stage, index) != ("stage", "index"):
            raise ValueError("missing pack header")
        base = stream.tell()
        self.index = {}
        for line in data.split(b"\n")[:-1]:
            key, offset, size = line.split(b"\t")
            self.index[key.decode()] = (base + int(offset), int(size))

    def read(self, key):
        offset, size = self.index[key]
        self.stream.seek(offset)
        return self.stream.read(size)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("pack")
    parser.add_argument("key", nargs="?", help="suite/name, 'shared libs' or a file hash")
    parser.add_argument("field", nargs="?", help="omit to list field names and sizes")
    parser.add_argument("nth", nargs="?", type=int, default=0, help="zero-based occurrence")
    args = parser.parse_args()
    with open(args.pack, "rb") as stream:
        pack = Pack(stream)
        if args.key is None:
            for key in pack.index:
                if key.startswith("case "):
                    print(key[5:])
            return
        for key in ("case " + args.key, "file " + args.key, args.key):
            if key in pack.index:
                break
        else:
            parser.error(f"unknown entry {args.key!r}")
        for name, value in fields(io.BytesIO(pack.read(key))):
            if args.field is None:
                print(name, len(value))
            elif name == args.field:
                if args.nth == 0:
                    sys.stdout.buffer.write(value)
                    return
                args.nth -= 1
        if args.field is not None:
            parser.error("field occurrence not found")


if __name__ == "__main__":
    try:
        main()
    except BrokenPipeError:
        sys.exit(0)
