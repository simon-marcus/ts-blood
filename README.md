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

The missing cases (18 in the first three rows, 5 of them again in the fourth) need an editor's requests. [Details](docs/STATUS.md).

- There is no language server and no JavaScript API.
- Tested on macOS (Apple Silicon) and [Linux x86-64](docs/LINUX.md).

## Speed

On Linux x86-64 (GitHub's 4-core runners), checking with `--noEmit`: median of 10 runs each, alternating, at `4e56827`.
Both print the same errors. On average (geometric mean) ts-blood is 1.49 times as fast as Go's `tsc` 7.1.2.

| Project | Go `tsc` | ts-blood | Times as fast | Memory, Go | Memory, ts-blood |
| --- | ---: | ---: | ---: | ---: | ---: |
| Excalidraw | 2.11 s | 1.30 s | 1.62 | 808 MiB | 607 MiB |
| tRPC | 2.56 s | 1.67 s | 1.54 | 1,239 MiB | 1,172 MiB |
| T3 Code, mobile | 8.90 s | 5.83 s | 1.53 | 2,424 MiB | 2,006 MiB |
| T3 Code, server | 18.71 s | 12.28 s | 1.52 | 4,579 MiB | 3,704 MiB |
| T3 Code, client runtime | 5.88 s | 3.90 s | 1.51 | 1,587 MiB | 1,189 MiB |
| Playwright | 1.28 s | 0.86 s | 1.50 | 647 MiB | 561 MiB |
| tRPC server | 0.37 s | 0.24 s | 1.50 | 216 MiB | 185 MiB |
| Sentry | 18.55 s | 12.45 s | 1.49 | 3,277 MiB | 3,329 MiB |
| T3 Code, web | 11.89 s | 8.12 s | 1.46 | 3,010 MiB | 2,666 MiB |
| TypeORM | 1.91 s | 1.33 s | 1.44 | 466 MiB | 468 MiB |
| VS Code | 28.79 s | 20.26 s | 1.42 | 7,681 MiB | 7,325 MiB |
| T3 Code, shared | 1.93 s | 1.39 s | 1.39 | 659 MiB | 559 MiB |

Measure it yourself with the [bench workflow](.github/workflows/bench.yml), described in [docs/LINUX.md](docs/LINUX.md).

### Against other type checkers

ts-blood is faster than Go's `tsc` everywhere. The others are faster than ts-blood, but for `bun check` on Sentry; ts-rust by about three times.
Same kind of machine, at `e1be3f1`, median of 10 alternating rounds, in seconds:

| Project | Go `tsc` 7.1.2 | ts-blood | `bun check` 1.5.0 | tsrs 7.1.0 | tsrs `--fast` | ts-rust 0.9.0 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| VS Code | 28.76 | 19.50 | 12.28 | 8.76 | 8.33 | 5.63 |
| Sentry | 14.22 | 9.67 | 15.32 | 4.75 | 4.17 | 3.33 |
| Excalidraw | 1.75 | 1.07 | 0.70 | 0.57 | 0.52 | 0.38 |
| Playwright | 2.12 | 1.40 | 0.94 | 0.65 | 0.62 | 0.46 |
| TypeORM | 1.08 | 0.70 | 0.48 | 0.39 | 0.38 | 0.26 |
| tRPC server | 0.34 | 0.22 | 0.19 | 0.13 | 0.13 | 0.10 |
| tRPC | 2.40 | 1.57 | 1.12 | 0.76 | 0.68 | 0.59 |
| T3 Code, shared | 2.19 | 1.57 | 0.86 | 0.63 | 0.60 | 0.47 |
| T3 Code, client runtime | 6.74 | 4.48 | 2.17 | 2.17 | 2.07 | 1.49 |
| T3 Code, mobile | 9.65 | 6.54 | 3.09 | 3.21 | 3.19 | 2.24 |
| T3 Code, web | 13.38 | 9.03 | 4.23 | 4.52 | 4.33 | 3.06 |
| T3 Code, server | 21.32 | 14.03 | 7.79 | 7.14 | 6.59 | 4.82 |
| **Times as fast as Go** | 1.00 | 1.50 | 2.31 | 3.05 | 3.22 | 4.35 |
| **Go's CPU time / its own** | 1.00 | 1.63 | 2.27 | 3.20 | 3.20 | 4.49 |
| **Go's memory / its own** | 1.00 | 1.21 | 3.19 | 2.28 | 2.41 | 1.94 |

ts-rust's `--fast` does the same as its default on four cores. ts-rust follows TypeScript 7.2.0-dev and reports two more errors in the
T3 Code client runtime; `bun check` leaves out the TS6305 errors in Sentry; else all report the same errors. ts-rattle, a port of ts-rust,
has no binary to download and wasn't measured. The [others workflow](.github/workflows/others.yml) repeats this.

## License

[Apache 2.0](LICENSE), as TypeScript. See the [notice](NOTICE.md).

Created in [T3 Code](https://t3.codes).
