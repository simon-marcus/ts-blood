/* Blood gives its worker threads 8 MiB of stack. A checker recurses deeper than that on real code, so
 * this definition, which the linker prefers to libc's, asks for more. Pages are only used when touched. */
#define _GNU_SOURCE
#include <dlfcn.h>
#include <pthread.h>
#include <stddef.h>
int pthread_attr_setstacksize(pthread_attr_t *attr, size_t bytes) {
    static int (*real)(pthread_attr_t *, size_t);
    if (!real) real = (int (*)(pthread_attr_t *, size_t))dlsym(RTLD_NEXT, "pthread_attr_setstacksize");
    if (bytes < ((size_t)1 << 30)) bytes = (size_t)1 << 30;
    return real(attr, bytes);
}

extern int stk_program(void);
struct job { int (*program)(void); int status; };
static void *deep_main(void *p) { struct job *j = p; j->status = j->program(); return NULL; }
/* Runs the program on a thread with a big stack, since the size of the main thread's can't be chosen. */
int tsb_run_deep(void) {
    struct job job = { stk_program, 1 };
    pthread_attr_t attr;
    pthread_t thread;
    if (pthread_attr_init(&attr) != 0) return 1;
    if (pthread_attr_setstacksize(&attr, (size_t)1 << 30) != 0) return 1;
    if (pthread_create(&thread, &attr, deep_main, &job) != 0) return 1;
    pthread_join(thread, NULL);
    return job.status;
}
