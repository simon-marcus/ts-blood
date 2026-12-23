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

#ifdef __GLIBC__
#include <malloc.h>
/* The heap of a thread grows by as many pages as the next allocation needs, with a system call each time that makes the
 * page faults of all threads wait: 75,000 calls to load tRPC. A thread gets 64 MiB of address space for its heap anyway.
 * With this much padding all of it is usable from the start, and untouched pages still cost nothing. The other two are
 * limits that glibc would adjust itself if nobody set the padding. Go's runtime also takes memory in pieces of 64 MiB. */
static void tune_malloc(void) {
    mallopt(M_TOP_PAD, 64 << 20);
    mallopt(M_MMAP_THRESHOLD, 1 << 20);
    mallopt(M_TRIM_THRESHOLD, 1 << 30);
}
#else
static void tune_malloc(void) {}
#endif

/* Runs the program on a thread with a big stack, since the size of the main thread's can't be chosen. */
int tsb_run_deep(void) {
    struct job job = { stk_program, 1 };
    pthread_attr_t attr;
    pthread_t thread;
    tune_malloc();
    if (pthread_attr_init(&attr) != 0) return 1;
    if (pthread_attr_setstacksize(&attr, (size_t)1 << 30) != 0) return 1;
    if (pthread_create(&thread, &attr, deep_main, &job) != 0) return 1;
    pthread_join(thread, NULL);
    return job.status;
}

/* A signal can arrive with all compiler workers blocked on mapper pipes.
 * Blood's SignalWatcher needs a polling thread. This path must also work
 * with one worker and cannot allocate, lock or enter Blood in the handler.
 * The mapper pool serializes updates. Reuse slots up to peak concurrency
 * and keep their addresses valid until process exit. */
#include <signal.h>
#include <stdatomic.h>
#include <stdlib.h>
#include <sys/wait.h>
#include <unistd.h>

struct mapper_slot { _Atomic int pid; struct mapper_slot *next; };
static _Atomic(struct mapper_slot *) children;

static void interrupted(int sig) {
    for (struct mapper_slot *s = atomic_load(&children); s; s = s->next) {
        int pid = atomic_load(&s->pid);
        if (pid > 0 && kill(pid, SIGKILL) == 0) waitpid(pid, NULL, 0);
    }
    raise(sig); /* SA_RESETHAND preserves the original signal status. */
}

void tsb_mapper_child(int pid) {
    struct mapper_slot *head = atomic_load(&children);
    for (struct mapper_slot *s = head; s; s = s->next) {
        if (atomic_load(&s->pid) == (pid < 0 ? -pid : 0)) {
            atomic_store(&s->pid, pid < 0 ? 0 : pid);
            return;
        }
    }
    if (pid <= 0) return;
    struct mapper_slot *s = malloc(sizeof(*s));
    if (!s) return;
    atomic_init(&s->pid, pid);
    s->next = head;
    atomic_store(&children, s);
    if (!head) {
        struct sigaction sa = {.sa_handler = interrupted, .sa_flags = SA_RESETHAND};
        sigemptyset(&sa.sa_mask);
        sigaction(SIGINT, &sa, NULL);
        sigaction(SIGTERM, &sa, NULL);
    }
}
