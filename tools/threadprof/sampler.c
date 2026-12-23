/* Samples every thread of a process from inside: see README.md. Loaded with DYLD_INSERT_LIBRARIES, so the
 * program needs no change, and neither root nor Xcode is needed. Every sample carries the cycles and instructions
 * that the thread has retired since its last one, so other load on the machine doesn't distort the result. */
#include <mach-o/dyld.h>
#include <mach-o/loader.h>
#include <mach/mach.h>
#include <pthread.h>
#include <pthread/qos.h>
#include <stdatomic.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/types.h>
#include <time.h>
#include <unistd.h>

extern int proc_pidinfo(int pid, int flavor, uint64_t arg, void *buffer, int size);
#define THREADCOUNTS 34 /* PROC_PIDTHREADCOUNTS */
struct counts { uint64_t instructions, cycles, user, system, energy; };
struct threadcounts { uint16_t len, r0; uint32_t r1; struct counts levels[8]; };

#define DEPTH 96
#define THREADS 256
struct known { uint64_t id; uint64_t cycles, instructions, user, system; uintptr_t top, bottom; };
static struct known known[THREADS];
static int known_count;
static FILE *out;
static pthread_mutex_t lock = PTHREAD_MUTEX_INITIALIZER;
static uintptr_t image_base;

static int read_counts(uint64_t id, struct known *k) {
    struct threadcounts t;
    memset(&t, 0, sizeof t);
    if (proc_pidinfo(getpid(), THREADCOUNTS, id, &t, sizeof t) <= 0) return 0;
    k->cycles = k->instructions = k->user = k->system = 0;
    for (int i = 0; i < t.len && i < 8; i++) {
        k->cycles += t.levels[i].cycles;
        k->instructions += t.levels[i].instructions;
        k->user += t.levels[i].user;
        k->system += t.levels[i].system;
    }
    return 1;
}

static struct known *find(uint64_t id, thread_t port) {
    for (int i = 0; i < known_count; i++) if (known[i].id == id) return &known[i];
    if (known_count == THREADS) return NULL;
    struct known *k = &known[known_count++];
    memset(k, 0, sizeof *k);
    k->id = id;
    pthread_t p = pthread_from_mach_thread_np(port);
    if (p) {
        k->top = (uintptr_t)pthread_get_stackaddr_np(p);
        k->bottom = k->top - pthread_get_stacksize_np(p);
    }
    return k;
}

static void sample_thread(thread_t port, uint32_t tick) {
    thread_identifier_info_data_t info;
    mach_msg_type_number_t n = THREAD_IDENTIFIER_INFO_COUNT;
    if (thread_info(port, THREAD_IDENTIFIER_INFO, (thread_info_t)&info, &n) != KERN_SUCCESS) return;
    struct known *k = find(info.thread_id, port);
    if (!k) return;
    uint64_t frames[DEPTH];
    uint32_t depth = 0;
    if (thread_suspend(port) != KERN_SUCCESS) return;
    arm_thread_state64_t s;
    n = ARM_THREAD_STATE64_COUNT;
    kern_return_t kr = thread_get_state(port, ARM_THREAD_STATE64, (thread_state_t)&s, &n);
    struct known now = *k;
    int ok = kr == KERN_SUCCESS && read_counts(k->id, &now);
    if (ok) {
        frames[depth++] = arm_thread_state64_get_pc(s);
        frames[depth++] = arm_thread_state64_get_lr(s);
        uintptr_t fp = arm_thread_state64_get_fp(s), low = arm_thread_state64_get_sp(s) - 64, high = k->top; /* Go keeps it just below sp */
        /* A goroutine's stack isn't the thread's: frames still lie one above the other, near each other. */
        if (low < k->bottom || low >= k->top) high = low + (1 << 20);
        while (depth < DEPTH && fp >= low && fp + 16 <= high && (fp & 7) == 0) {
            uint64_t pair[2];
            vm_size_t got = 0;
            if (vm_read_overwrite(mach_task_self(), fp, 16, (vm_address_t)pair, &got) != KERN_SUCCESS) break;
            if ((pair[1] & 0x0000FFFFFFFFFFFFull) < 4096) break;
            frames[depth++] = pair[1] & 0x0000FFFFFFFFFFFFull;
            if (pair[0] <= fp) break;
            fp = pair[0];
        }
    }
    thread_resume(port);
    if (!ok || now.cycles == k->cycles) return;
    uint64_t head[6] = { ((uint64_t)tick << 32) | depth, k->id, now.cycles - k->cycles, now.instructions - k->instructions,
        now.user - k->user, now.system - k->system };
    k->cycles = now.cycles; k->instructions = now.instructions; k->user = now.user; k->system = now.system;
    pthread_mutex_lock(&lock);
    if (out) { fwrite(head, 8, 6, out); fwrite(frames, 8, depth, out); }
    pthread_mutex_unlock(&lock);
}

static void *run(void *arg) {
    useconds_t us = (useconds_t)(uintptr_t)arg;
    thread_t self = mach_thread_self();
    pthread_set_qos_class_self_np(QOS_CLASS_USER_INTERACTIVE, 0);
    for (uint32_t tick = 0;; tick++) {
        usleep(us);
        thread_act_array_t list;
        mach_msg_type_number_t count;
        if (task_threads(mach_task_self(), &list, &count) != KERN_SUCCESS) continue;
        for (mach_msg_type_number_t i = 0; i < count; i++) {
            if (list[i] != self) sample_thread(list[i], tick);
            mach_port_deallocate(mach_task_self(), list[i]);
        }
        vm_deallocate(mach_task_self(), (vm_address_t)list, count * sizeof *list);
    }
    return NULL;
}

static void finish(void) {
    pthread_mutex_lock(&lock);
    if (out) { fclose(out); out = NULL; }
    pthread_mutex_unlock(&lock);
}

static void quit(int status) { finish(); _exit(status); }
__attribute__((used, section("__DATA,__interpose"))) static struct { const void *new, *old; } hooks[] = { { (void *)quit, (void *)_exit } };

__attribute__((constructor)) static void start(void) {
    const char *path = getenv("THREADPROF_OUT");
    if (!path || !(out = fopen(path, "wb"))) return;
    setvbuf(out, NULL, _IOFBF, 1 << 20);
    const char *us = getenv("THREADPROF_US");
    /* The offsets that the report looks up are from the header of the executable. Image 0 may be this library. */
    for (uint32_t i = 0; i < _dyld_image_count(); i++) {
        const struct mach_header *h = _dyld_get_image_header(i);
        if (h->filetype == MH_EXECUTE) image_base = (uintptr_t)h;
    }
    uint64_t head[2] = { 0x31464f5250524854ull, image_base };
    fwrite(head, 8, 2, out);
    atexit(finish);
    pthread_t t;
    pthread_create(&t, NULL, run, (void *)(uintptr_t)(us ? atoi(us) : 1000));
    pthread_detach(t);
}
