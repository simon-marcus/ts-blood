<img src="assets/icon.svg" width="64" height="64" alt="">

# ts-blood

The TypeScript 7 compiler, designed for and written in [Blood](https://github.com/anomalyco/blood).

> [!WARNING]
> **An experiment.** It passes nearly all of TypeScript's own compiler tests, but few people have run it on real code.
> For real work, use [TypeScript](https://github.com/microsoft/TypeScript).

The aim is the same output as `tsc` 7.1.2, faster. It isn't an automatic translation of the Go source: the data
layout, the ownership and the parallelism are designed for Blood, in ordinary checked code.

## Set up

You need Blood 0.0.19, Clang 16 or later and, for the reference compiler, Go 1.27.

```sh
tools/setup.sh   # fetches TypeScript 7.1.2 into .ref/ and builds the reference tsc
```

```sh
tools/execute/build.sh                      # builds out/execute/tsc
out/execute/tsc --noEmit -p path/to/project
```

The fastest build is optimised with a profile of the compiler at work. `tools/execute/build.sh --pgo` makes the profile
from four open source projects, none of which is measured below. It needs `llvm-profdata` beside Clang, git and npm, and takes
2 minutes on 18 cores, 17 on 4.

## Status

Compared byte for byte with the reference output of TypeScript 7.1.2, on December 23, 2026:

| TypeScript's own tests | Same | Total |
| --- | ---: | ---: |
| Errors | 14,115 | 14,133 |
| Types | 13,361 | 13,379 |
| Symbols | 13,361 | 13,379 |
| JavaScript and declaration files | 12,536 | 12,541 |
| Source maps | 153 | 153 |
| Command line, `--build`, `--watch` | 775 | 775 |
| All cases run as a command, against Go's `tsc` | 13,240 | 13,240 |

The missing cases (18 in the first three rows, 5 of them again in the fourth) need an editor's requests. [Details](docs/STATUS.md).

- There is no language server and no JavaScript API.
- Tested on macOS (Apple Silicon) and [Linux x86-64](docs/LINUX.md).

## Speed

On Linux x86-64 (GitHub's 4-core runners), checking with `--noEmit`: median of 10 runs each, alternating, at `35ce97c`.
Both print the same errors. On average (geometric mean) ts-blood is 1.98 times as fast as Go's `tsc` 7.1.2.

| Project | Go `tsc` | ts-blood | Times as fast | Memory, Go | Memory, ts-blood |
| --- | ---: | ---: | ---: | ---: | ---: |
| T3 Code, client runtime | 8.03 s | 3.77 s | 2.13 | 1,635 MiB | 1,110 MiB |
| T3 Code, shared | 2.69 s | 1.27 s | 2.12 | 659 MiB | 523 MiB |
| T3 Code, server | 25.31 s | 12.04 s | 2.10 | 4,617 MiB | 3,365 MiB |
| T3 Code, mobile | 11.48 s | 5.54 s | 2.07 | 2,375 MiB | 1,685 MiB |
| T3 Code, web | 15.89 s | 7.68 s | 2.07 | 3,120 MiB | 2,307 MiB |
| Excalidraw | 1.92 s | 0.93 s | 2.06 | 829 MiB | 582 MiB |
| TypeORM | 1.84 s | 0.93 s | 1.99 | 481 MiB | 425 MiB |
| Sentry | 17.35 s | 8.81 s | 1.97 | 3,348 MiB | 2,906 MiB |
| VS Code | 24.60 s | 13.23 s | 1.86 | 7,611 MiB | 6,648 MiB |
| tRPC | 2.42 s | 1.32 s | 1.84 | 1,243 MiB | 1,119 MiB |
| Playwright | 1.48 s | 0.82 s | 1.81 | 647 MiB | 526 MiB |
| tRPC server | 0.34 s | 0.19 s | 1.78 | 216 MiB | 179 MiB |

Measure it yourself with the [bench workflow](.github/workflows/bench.yml), described in [docs/LINUX.md](docs/LINUX.md).

### Against other type checkers

ts-blood is faster than Go's `tsc` everywhere. The others are faster than ts-blood, but for `bun check` on Sentry and the tRPC server; ts-rust by
2.4 times on average.
Same kind of machine, at `86a80b2`, median of 10 alternating rounds, in seconds:

| Project | Go `tsc` 7.1.2 | ts-blood | `bun check` 1.5.0 | tsrs 7.1.0 | tsrs `--fast` | ts-rust 0.9.0 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| VS Code | 27.75 | 15.47 | 11.91 | 9.14 | 8.76 | 6.34 |
| Sentry | 12.98 | 6.84 | 13.36 | 4.11 | 3.58 | 2.77 |
| Excalidraw | 2.21 | 1.11 | 0.93 | 0.71 | 0.65 | 0.45 |
| Playwright | 1.53 | 0.79 | 0.66 | 0.48 | 0.46 | 0.34 |
| TypeORM | 1.12 | 0.59 | 0.49 | 0.41 | 0.39 | 0.27 |
| tRPC server | 0.41 | 0.23 | 0.24 | 0.15 | 0.16 | 0.11 |
| tRPC | 2.96 | 1.63 | 1.48 | 0.96 | 0.86 | 0.72 |
| T3 Code, shared | 2.58 | 1.22 | 1.07 | 0.67 | 0.63 | 0.48 |
| T3 Code, client runtime | 7.75 | 3.65 | 2.59 | 2.23 | 2.10 | 1.50 |
| T3 Code, mobile | 11.56 | 5.53 | 3.69 | 3.32 | 3.29 | 2.26 |
| T3 Code, web | 15.74 | 7.59 | 4.99 | 4.61 | 4.42 | 3.05 |
| T3 Code, server | 25.20 | 12.18 | 9.36 | 7.44 | 6.96 | 4.87 |
| **Times as fast as Go** | 1.00 | 1.96 | 2.27 | 3.20 | 3.39 | 4.66 |
| **Go's CPU time / its own** | 1.00 | 2.14 | 2.21 | 3.34 | 3.35 | 4.73 |
| **Go's memory / its own** | 1.00 | 1.26 | 3.17 | 2.27 | 2.39 | 1.93 |

ts-rust's `--fast` does the same as its default on four cores. ts-rust follows TypeScript 7.2.0-dev and reports two more errors in the
T3 Code client runtime; `bun check` leaves out the TS6305 errors in Sentry; else all report the same errors. ts-rattle, a port of ts-rust,
has no binary to download and wasn't measured. The [others workflow](.github/workflows/others.yml) repeats this.

## License

[Apache 2.0](LICENSE), as TypeScript. See the [notice](NOTICE.md).

Created in [T3 Code](https://t3.codes).
