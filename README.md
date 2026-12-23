<img src="assets/icon.svg" width="64" height="64" alt="">

# ts-blood

The TypeScript 7 compiler, designed for and written in [Blood](https://github.com/anomalyco/blood).

> [!WARNING]
> **An experiment.** It passes nearly all of TypeScript's own compiler tests, but few people have run it on real code, and
> it isn't clearly faster than Go's `tsc` yet. For real work, use [TypeScript](https://github.com/microsoft/TypeScript).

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
- Speed is about level with Go's `tsc` on real projects, on macOS. Proper benchmarks will follow.
- Tested on macOS (Apple Silicon) and [Linux x86-64](docs/LINUX.md).

## License

[Apache 2.0](LICENSE), as TypeScript. See the [notice](NOTICE.md).

Created in [T3 Code](https://t3.codes).
