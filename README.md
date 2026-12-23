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

On Linux x86-64 (GitHub's 4-core runners), checking with `--noEmit`: median of 10 runs each, alternating, at `6ef3884`.
Both print the same errors. On average (geometric mean) ts-blood is 1.38 times as fast as Go's `tsc` 7.1.2.

| Project | Go `tsc` | ts-blood | Times as fast | Memory, Go | Memory, ts-blood |
| --- | ---: | ---: | ---: | ---: | ---: |
| Playwright | 1.33 s | 0.92 s | 1.45 | 650 MiB | 561 MiB |
| T3 Code, server | 13.32 s | 9.27 s | 1.44 | 4,613 MiB | 3,690 MiB |
| tRPC server | 0.54 s | 0.38 s | 1.41 | 216 MiB | 187 MiB |
| Excalidraw | 2.18 s | 1.55 s | 1.40 | 806 MiB | 652 MiB |
| T3 Code, mobile | 6.26 s | 4.47 s | 1.40 | 2,477 MiB | 2,057 MiB |
| T3 Code, client runtime | 4.08 s | 2.93 s | 1.39 | 1,635 MiB | 1,262 MiB |
| T3 Code, web | 8.35 s | 6.11 s | 1.37 | 3,139 MiB | 2,772 MiB |
| VS Code | 28.11 s | 20.63 s | 1.36 | 7,633 MiB | 7,672 MiB |
| Sentry | 17.56 s | 13.00 s | 1.35 | 3,272 MiB | 3,461 MiB |
| tRPC | 3.91 s | 2.94 s | 1.33 | 1,243 MiB | 1,225 MiB |
| T3 Code, shared | 1.35 s | 1.02 s | 1.33 | 666 MiB | 578 MiB |
| TypeORM | 0.98 s | 0.74 s | 1.32 | 459 MiB | 467 MiB |

Measure it yourself with the [bench workflow](.github/workflows/bench.yml), described in [docs/LINUX.md](docs/LINUX.md).

## License

[Apache 2.0](LICENSE), as TypeScript. See the [notice](NOTICE.md).

Created in [T3 Code](https://t3.codes).
