# Experiments behind the design

Each folder is a package of its own, outside the workspace. Copy it somewhere and run `blood build --release -o x && ./x`.

- `freeze`: copying many files' trees into one array in parallel, and walking by global id or by (file, id).
- `stack`: running the whole program, and Blood's workers, on 1 GB stacks.
