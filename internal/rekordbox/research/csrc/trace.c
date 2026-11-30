// Function I/O tracer for the runtime harness (alternative to probe.c, same brk/trampoline idea).
// Env TRACE="entry:ret1/ret2/...;..." (hex vmaddrs), TRACE_OUT=file, TRACE_MAX=max records/function.
// At entry: record E{fid, depth, x0..x7, d0..d7, stack words sp[0..23]} plus a dump of every
// argument word that is (a) a MatArray-like object (first word = malloc block) -> header 0x20 + block,
// or (b) itself a malloc block -> block.  At a ret site: record X{fid, x0, d0} + the same argument
// words dumped again (outputs written through references).
// Record format: u32 tag ('E' or 'X'), u32 fid, u32 hit, u64 x[8], u64 d[8], u64 stk[24],
//   u32 ndump, ndump x (u32 argslot, u32 kind, u64 hdr[4], u64 size, bytes)
// argslot: 0..7 = x0..x7, 8..31 = stack word (slot-8).  kind 1 = MatArray-like, 2 = raw block.
#include <signal.h>
#include <sys/mman.h>
#include <pthread.h>
#include <libkern/OSCacheControl.h>
#include <malloc/malloc.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <sys/ucontext.h>
#include <mach/mach.h>
#include <mach/mach_vm.h>
#define MAXS 512
#define NSTK 24
static uintptr_t tbase; static int ns; static uint64_t saddr[MAXS]; static int sfid[MAXS], sisret[MAXS];
static uint32_t *ttramp; static FILE *tout; static int tmax = 1 << 30; static uint32_t thits[MAXS];
static uint64_t saved[64][32]; static int depth;   // per-depth saved argument words
static int fid_of_entry[MAXS]; static int nmem; static int memoff[64];
static int saferead(uint64_t p, uint64_t *out);
static int is_heap(uint64_t p) { return p > 0x1000 && (p & 7) == 0 && malloc_size((void*)p) > 0; }
static int saferead(uint64_t p, uint64_t *out) {   // 8-byte read that cannot fault
  if (p < 0x100000 || (p & 3) || p >= 0x0000800000000000ULL) return 0;
  mach_vm_size_t got = 0;
  return mach_vm_read_overwrite(mach_task_self(), p, 8, (mach_vm_address_t)out, &got) == KERN_SUCCESS && got == 8; }
static void dumpwords(uint64_t *w) {
  uint32_t nd = 0; long pos = ftell(tout); fwrite(&nd, 4, 1, tout);
  for (int k = 0; k < 8 + NSTK; k++) {
    uint64_t p = w[k];
    if (is_heap(p)) {
      uint32_t s = k, kind = 2; uint64_t hdr[4] = {0}, z = malloc_size((void*)p);
      // MatArray stored inside a heap object? (first word heap)
      fwrite(&s, 4, 1, tout); fwrite(&kind, 4, 1, tout); fwrite(hdr, 8, 4, tout); fwrite(&z, 8, 1, tout);
      fwrite((void*)p, 1, z, tout); nd++;
      uint64_t q = *(uint64_t*)p;
      if (is_heap(q) && z >= 0x18) { kind = 1; memcpy(hdr, (void*)p, z >= 0x20 ? 0x20 : 0x18); z = malloc_size((void*)q);
        fwrite(&s, 4, 1, tout); fwrite(&kind, 4, 1, tout); fwrite(hdr, 8, 4, tout); fwrite(&z, 8, 1, tout);
        fwrite((void*)q, 1, z, tout); nd++; }
    } else {   // (k == 0 too: a stack MatArray as `this` of a MatArray method)
      uint64_t q = 0;
      if (saferead(p, &q) && is_heap(q)) { uint32_t s = k, kind = 1; uint64_t hdr[4]; memcpy(hdr, (void*)p, 0x20);
        uint64_t z = malloc_size((void*)q);
        fwrite(&s, 4, 1, tout); fwrite(&kind, 4, 1, tout); fwrite(hdr, 8, 4, tout); fwrite(&z, 8, 1, tout);
        fwrite((void*)q, 1, z, tout); nd++; }
      else if (saferead(p, &q) && q > 0x100000 && (q & 7) == 0) {   // linked view into a heap block
        uint64_t hdr[4]; int okh = 1;
        for (int j = 0; j < 4; j++) if (!saferead(p + 8 * j, &hdr[j])) okh = 0;
        uint64_t n = hdr[3] & 0xFFFFFFFF;
        if (okh && n > 0 && n <= (1u << 20) && ((hdr[3] >> 32) & 0xFF) == 1) {
          uint64_t z = n * 8; uint8_t *buf = malloc(z); mach_vm_size_t got = 0;
          if (buf && mach_vm_read_overwrite(mach_task_self(), q, z, (mach_vm_address_t)buf, &got) == KERN_SUCCESS && got == z) {
            uint32_t s = k, kind = 1;
            fwrite(&s, 4, 1, tout); fwrite(&kind, 4, 1, tout); fwrite(hdr, 8, 4, tout); fwrite(&z, 8, 1, tout);
            fwrite(buf, 1, z, tout); nd++; }
          free(buf); }
      }
    }
  }
  // kind 3: 64 raw bytes behind any other readable pointer (stack out-params); kind 4: member
  // MatArrays of this (x0) at the offsets listed in TRACE_MEMBERS (slot = 0x1000 + offset).
  for (int k = 0; k < 8 + NSTK; k++) {
    uint64_t p = w[k], q;
    if (k == 0 || is_heap(p) || !saferead(p & ~7ULL, &q)) continue;
    uint8_t buf[64]; mach_vm_size_t got = 0;
    if (mach_vm_read_overwrite(mach_task_self(), p & ~7ULL, 64, (mach_vm_address_t)buf, &got) != KERN_SUCCESS || got != 64) continue;
    uint32_t s = k, kind = 3; uint64_t hdr[4] = {p & 7, 0, 0, 0}, z = 64;   // hdr[0] = misalignment
    fwrite(&s, 4, 1, tout); fwrite(&kind, 4, 1, tout); fwrite(hdr, 8, 4, tout); fwrite(&z, 8, 1, tout); fwrite(buf, 1, 64, tout); nd++;
  }
  for (int m = 0; m < nmem; m++) {
    uint64_t a = w[0] + memoff[m], q;
    if (!saferead(a, &q) || !is_heap(q)) continue;
    uint32_t s = 0x1000 + memoff[m], kind = 4; uint64_t hdr[4]; memcpy(hdr, (void*)a, 0x20);
    uint64_t z = malloc_size((void*)q);
    fwrite(&s, 4, 1, tout); fwrite(&kind, 4, 1, tout); fwrite(hdr, 8, 4, tout); fwrite(&z, 8, 1, tout);
    fwrite((void*)q, 1, z, tout); nd++;
  }
  long end = ftell(tout); fseek(tout, pos, SEEK_SET); fwrite(&nd, 4, 1, tout); fseek(tout, end, SEEK_SET);
}
static void thandler(int sig, siginfo_t *si, void *uc_) {
  ucontext_t *uc = uc_; struct __darwin_arm_thread_state64 *ss = &uc->uc_mcontext->__ss;
  uintptr_t pc = (uintptr_t)ss->__pc;
  if (pc >= (uintptr_t)ttramp && pc < (uintptr_t)ttramp + 8 * MAXS) {
    int i = (pc - (uintptr_t)ttramp) / 8; ss->__pc = tbase + saddr[i] - 0x100000000ULL + 4; return; }
  uint64_t a = pc - tbase + 0x100000000ULL;
  for (int i = 0; i < ns; i++) if (saddr[i] == a) {
    int f = sfid[i]; uint32_t h = thits[i]++;
    uint64_t *w;
    if (!sisret[i]) {
      w = saved[depth < 63 ? depth : 63];
      for (int k = 0; k < 8; k++) w[k] = ss->__x[k];
      for (int k = 0; k < NSTK; k++) w[8 + k] = ((uint64_t*)ss->__sp)[k];
      depth++;
    } else { depth = depth > 0 ? depth - 1 : 0; w = saved[depth < 63 ? depth : 63]; }
    if (h < (uint32_t)tmax) {
      uint32_t tag = sisret[i] ? 'X' : 'E'; uint32_t ff = f;
      fwrite(&tag, 4, 1, tout); fwrite(&ff, 4, 1, tout); fwrite(&h, 4, 1, tout);
      uint64_t x[8], d[8];
      for (int k = 0; k < 8; k++) { x[k] = ss->__x[k]; memcpy(&d[k], &uc->uc_mcontext->__ns.__v[k], 8); }
      fwrite(x, 8, 8, tout); fwrite(d, 8, 8, tout); fwrite(w + 8, 8, NSTK, tout);
      dumpwords(w); fflush(tout);
    }
    ss->__pc = (uintptr_t)(ttramp + 2 * i); return; }
  fprintf(stderr, "trace: unexpected trap at %#llx\n", (unsigned long long)a); abort();
}
// Patching is done by the Python side (brk #1 at every site in a copy of librb); we only need
// the original instruction words, passed as entry=word:ret=word/... in TRACE.
void trace_init(uintptr_t base) {
  const char *s = getenv("TRACE"); if (!s || !*s) return;
  tbase = base; tout = fopen(getenv("TRACE_OUT"), "wb");
  if (getenv("TRACE_MAX")) tmax = atoi(getenv("TRACE_MAX"));
  if (getenv("TRACE_MEMBERS")) { char *m = strdup(getenv("TRACE_MEMBERS")), *u;
    while ((u = strsep(&m, ",")) && nmem < 64) if (*u) memoff[nmem++] = (int)strtol(u, 0, 16); }
  ttramp = mmap(0, 8 * MAXS, PROT_READ | PROT_WRITE | PROT_EXEC, MAP_PRIVATE | MAP_ANON | MAP_JIT, -1, 0);
  pthread_jit_write_protect_np(0);
  char *d = strdup(s), *t; int fid = 0;
  while ((t = strsep(&d, ";"))) { if (!*t) continue;   // "fid|addr:word|addr:word..." first = entry
    char *u; int first = 1; fid = atoi(strsep(&t, "|"));
    while ((u = strsep(&t, "|"))) { unsigned long long a; unsigned w; sscanf(u, "%llx:%x", &a, &w);
      saddr[ns] = a; sfid[ns] = fid; sisret[ns] = !first; first = 0;
      ttramp[2 * ns] = w; ttramp[2 * ns + 1] = 0xd4200040; ns++; } }
  pthread_jit_write_protect_np(1); sys_icache_invalidate(ttramp, 8 * MAXS);
  struct sigaction sa = {0}; sa.sa_sigaction = thandler; sa.sa_flags = SA_SIGINFO; sigaction(SIGTRAP, &sa, 0);
}
void trace_fini(void) { if (tout) fclose(tout); }
