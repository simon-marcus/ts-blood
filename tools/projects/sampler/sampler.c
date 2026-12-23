// A sampler for machines where `sample` hangs. Preloaded with DYLD_INSERT_LIBRARIES; SIGPROF comes after each
// SAMPLE_US microseconds of CPU time and records the stack over the frame pointers. Written to SAMPLE_OUT at exit.
#include <mach-o/dyld.h>
#include <pthread.h>
#include <signal.h>
#include <stdatomic.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/time.h>
#include <sys/ucontext.h>
#include <unistd.h>

#define DEPTH 96
#define COUNT 60000
static uint64_t (*stacks)[DEPTH];
static atomic_uint used;

static void on_signal(int sig, siginfo_t *info, void *context) {
    unsigned i = atomic_fetch_add(&used, 1);
    if (i >= COUNT) return;
    ucontext_t *u = context;
    uint64_t *out = stacks[i];
    uintptr_t fp = __darwin_arm_thread_state64_get_fp(u->uc_mcontext->__ss);
    int n = 0;
    out[n++] = __darwin_arm_thread_state64_get_pc(u->uc_mcontext->__ss);
    out[n++] = __darwin_arm_thread_state64_get_lr(u->uc_mcontext->__ss) & 0x7fffffffffffull;
    char *top = pthread_get_stackaddr_np(pthread_self());
    char *low = top - pthread_get_stacksize_np(pthread_self());
    while (n < DEPTH && (char *)fp > low && (char *)fp + 16 <= top && (fp & 15) == 0) {
        uint64_t *frame = (uint64_t *)fp;
        out[n++] = frame[1] & 0x7fffffffffffull;
        if (frame[0] <= fp) break;
        fp = frame[0];
    }
}

static void finish(void) {
    struct itimerval off = {0};
    setitimer(ITIMER_PROF, &off, 0);
    FILE *f = fopen(getenv("SAMPLE_OUT"), "wb");
    if (!f) return;
    uint32_t image = 0;
    while (_dyld_get_image_header(image)->filetype != MH_EXECUTE) image++;
    uint64_t head[2] = {(uint64_t)_dyld_get_image_vmaddr_slide(image), DEPTH};
    fwrite(head, 8, 2, f);
    unsigned n = atomic_load(&used);
    fwrite(stacks, sizeof *stacks, n < COUNT ? n : COUNT, f);
    fclose(f);
}

static void leave(int code) {
    finish();
    _exit(code);
}
__attribute__((used, section("__DATA,__interpose"))) static struct { void *new, *old; } interpose[] = {{leave, _exit}};
static void ended(void) { finish(); }

__attribute__((constructor)) static void begin(void) {
    if (!getenv("SAMPLE_OUT")) return;
    stacks = calloc(COUNT, sizeof *stacks);
    struct sigaction a = {.sa_sigaction = on_signal, .sa_flags = SA_SIGINFO | SA_RESTART};
    sigaction(SIGPROF, &a, 0);
    atexit(ended);
    int us = getenv("SAMPLE_US") ? atoi(getenv("SAMPLE_US")) : 1000;
    struct itimerval on = {{0, us}, {0, us}};
    setitimer(ITIMER_PROF, &on, 0);
}
