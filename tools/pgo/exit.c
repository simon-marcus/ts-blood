/* tsc leaves by _exit, which skips the handler that writes the counters. Loaded in front of libc while training on Linux,
 * this takes the first _exit through exit. macOS needs nothing: there the counters live in the mapped file (%c). */
#include <stdatomic.h>
#include <stdlib.h>
#include <sys/syscall.h>
#include <unistd.h>
void _exit(int status) {
    static atomic_flag left = ATOMIC_FLAG_INIT;
    if (!atomic_flag_test_and_set(&left)) exit(status);
    for (;;) syscall(SYS_exit_group, status);
}
