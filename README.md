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

On Linux x86-64 (GitHub's 4-core runners), checking with `--noEmit`: median of 10 runs each, alternating, at `cdb8909`.
Both print the same errors. On average (geometric mean) ts-blood is 1.43 times as fast as Go's `tsc` 7.1.2.

| Project | Go `tsc` | ts-blood | Times as fast | Memory, Go | Memory, ts-blood |
| --- | ---: | ---: | ---: | ---: | ---: |
| Playwright | 1.44 s | 0.94 s | 1.53 | 648 MiB | 568 MiB |
| Excalidraw | 2.16 s | 1.43 s | 1.52 | 824 MiB | 624 MiB |
| Sentry | 14.66 s | 10.03 s | 1.46 | 3,446 MiB | 3,427 MiB |
| T3 Code, server | 22.64 s | 15.60 s | 1.45 | 4,632 MiB | 3,736 MiB |
| TypeORM | 1.88 s | 1.30 s | 1.45 | 471 MiB | 480 MiB |
| T3 Code, mobile | 10.71 s | 7.44 s | 1.44 | 2,407 MiB | 1,996 MiB |
| T3 Code, web | 14.44 s | 10.08 s | 1.43 | 3,132 MiB | 2,720 MiB |
| T3 Code, client runtime | 6.96 s | 4.92 s | 1.41 | 1,602 MiB | 1,199 MiB |
| tRPC | 3.04 s | 2.15 s | 1.41 | 1,284 MiB | 1,223 MiB |
| VS Code | 29.14 s | 20.81 s | 1.40 | 7,749 MiB | 7,456 MiB |
| tRPC server | 0.42 s | 0.31 s | 1.37 | 217 MiB | 189 MiB |
| T3 Code, shared | 2.35 s | 1.75 s | 1.34 | 654 MiB | 559 MiB |

Measure it yourself with the [bench workflow](.github/workflows/bench.yml), described in [docs/LINUX.md](docs/LINUX.md).

## License

[Apache 2.0](LICENSE), as TypeScript. See the [notice](NOTICE.md).

Created in [T3 Code](https://t3.codes).
