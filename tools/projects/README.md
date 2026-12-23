# Real projects against Go

- `projects.py run --checkers 1,4 --counts` checks open source projects in `out/projects` with Go's compiler and with
  ours, and compares stdout, the exit code and the numbers of types, instantiations and symbols. All must be equal.
- `projects.py cases` does the same with the small projects in `cases`. Each is a difference that was once found.
- `projects.py times` prints times and memory of both.
- `mutate.py` makes copies of a project with seeded mistakes (a property less, an argument less, `?.` made `.`, type names
  swapped) and compares the errors.

The checkouts are at the commits of `tools/linux/projects.py`. Install them with `--ignore-scripts`: a project's own scripts
never run. To see where time goes use `tools/threadprof`.
