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

On Linux x86-64 (GitHub's 4-core runners), checking with `--noEmit`: median of 10 runs each, alternating, at `8bcae01`.
Both print the same errors. On average (geometric mean) ts-blood is 1.23 times as fast as Go's `tsc` 7.1.2.

| Project | Go `tsc` | ts-blood | Times as fast | Memory, Go | Memory, ts-blood |
| --- | ---: | ---: | ---: | ---: | ---: |
| tRPC server | 0.56 s | 0.40 s | 1.40 | 219 MiB | 187 MiB |
| Playwright | 2.00 s | 1.46 s | 1.37 | 648 MiB | 555 MiB |
| Excalidraw | 1.80 s | 1.37 s | 1.31 | 820 MiB | 646 MiB |
| TypeORM | 1.05 s | 0.80 s | 1.31 | 463 MiB | 459 MiB |
| tRPC | 4.12 s | 3.17 s | 1.30 | 1,265 MiB | 1,205 MiB |
| T3 Code, server | 19.39 s | 14.97 s | 1.30 | 4,581 MiB | 3,541 MiB |
| VS Code | 21.34 s | 16.56 s | 1.29 | 7,586 MiB | 7,495 MiB |
| Sentry | 12.49 s | 9.98 s | 1.25 | 3,419 MiB | 3,430 MiB |
| T3 Code, shared | 1.94 s | 1.58 s | 1.23 | 656 MiB | 561 MiB |
| T3 Code, mobile | 8.72 s | 8.06 s | 1.08 | 2,393 MiB | 2,002 MiB |
| T3 Code, client runtime | 5.85 s | 5.47 s | 1.07 | 1,639 MiB | 1,217 MiB |
| T3 Code, web | 11.64 s | 12.03 s | 0.97 | 2,951 MiB | 2,707 MiB |

Measure it yourself with the [bench workflow](.github/workflows/bench.yml), described in [docs/LINUX.md](docs/LINUX.md).

## License

[Apache 2.0](LICENSE), as TypeScript. See the [notice](NOTICE.md).

Created in [T3 Code](https://t3.codes).
