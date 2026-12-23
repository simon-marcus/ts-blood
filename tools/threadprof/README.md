# threadprof

Says in which function, phase and thread a program spends cycles and instructions. It needs macOS on Apple silicon and
neither root nor Xcode, and it reads Go's binaries as well as Blood's, so that the two can be compared phase by phase.

- `run.sh OUT PROGRAM ARGS...` runs a program with `sampler.c` in it. A thread of the sampler stops the others about
  every millisecond (`THREADPROF_US`) and writes down their stacks and the cycles and instructions that the kernel has
  counted for each since the last time.
- `report.py PROGRAM OUT...` prints the functions by cycles, with instructions per cycle (IPC). Several files are added
  up. The other views: `--inclusive`, `--under REGEX`, `--callers REGEX`, `--asm REGEX`, `--system`, `--threads`,
  `--timeline N`, `--ticks A:B`, `--phases FILE`, `--groups FILE` and `--critical REGEX` (the largest thread below a
  function against the sum: what more threads or a better balance could give).
- `ab.py [-n RUNS] [-C DIR] PROGRAM... -- ARGS` runs programs in turn and prints medians. Use it for before and after:
  instructions repeat to about 1 % even on a busy machine, cycles to about 5 %, wall time doesn't repeat.
- `against.py BLOOD.txt GO.txt` puts the functions of the checker beside Go's, by the instructions that Blood takes more.
  That finds work that Go doesn't do: it showed that sorting the constituents of unions took three times as much.

What to know:

- Build with `blood build cmd/tsc --release --symbols`. Inlined functions count for their caller.
- Blood's and Go's frame pointers give whole stacks. Samples in the system libraries belong to `(system)`; `--system`
  shows which function of the program called them.
- A sample stands for all cycles since the one before it in the same thread. A function that runs shorter than the
  interval is right only on average, so take three runs or more.
- Cache and branch misses can't be had without root. A low IPC together with `--asm` shows where they are.
- Go finds its files through `$PWD`: start both programs from the same physical directory, not through a symbolic link.
- A PGO profile needs `LLVM_PROFILE_FILE=NAME%c.profraw`. Without `%c` it stays empty, since `tsc` ends by `_exit`.
