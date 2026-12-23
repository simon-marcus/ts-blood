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

On Linux x86-64 (GitHub's 4-core runners), checking with `--noEmit`: median of 10 runs each, alternating, at `2e9ce76`.
Both print the same errors. On average (geometric mean) ts-blood is 1.35 times as fast as Go's `tsc` 7.1.2.

| Project | Go `tsc` | ts-blood | Times as fast | Memory, Go | Memory, ts-blood |
| --- | ---: | ---: | ---: | ---: | ---: |
| Playwright | 1.85 s | 1.28 s | 1.45 | 648 MiB | 562 MiB |
| Excalidraw | 2.03 s | 1.41 s | 1.44 | 823 MiB | 652 MiB |
| T3 Code, server | 22.47 s | 15.88 s | 1.42 | 4,527 MiB | 3,699 MiB |
| VS Code | 38.17 s | 27.87 s | 1.37 | 7,549 MiB | 7,632 MiB |
| tRPC server | 0.35 s | 0.26 s | 1.35 | 219 MiB | 185 MiB |
| T3 Code, client runtime | 6.92 s | 5.14 s | 1.35 | 1,629 MiB | 1,261 MiB |
| T3 Code, web | 13.96 s | 10.49 s | 1.33 | 3,086 MiB | 2,775 MiB |
| tRPC | 2.64 s | 1.99 s | 1.33 | 1,267 MiB | 1,227 MiB |
| Sentry | 14.47 s | 11.06 s | 1.31 | 3,447 MiB | 3,453 MiB |
| T3 Code, mobile | 10.04 s | 7.70 s | 1.30 | 2,380 MiB | 2,048 MiB |
| TypeORM | 1.10 s | 0.85 s | 1.28 | 464 MiB | 469 MiB |
| T3 Code, shared | 2.26 s | 1.79 s | 1.26 | 660 MiB | 579 MiB |

Measure it yourself with the [bench workflow](.github/workflows/bench.yml), described in [docs/LINUX.md](docs/LINUX.md).

## License

[Apache 2.0](LICENSE), as TypeScript. See the [notice](NOTICE.md).

Created in [T3 Code](https://t3.codes).
