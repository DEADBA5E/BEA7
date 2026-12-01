// In-process breakpoint support: brk #1 patched into a copy of librb at probe sites (the v0 probe.py did the patching; see doc/spec/00-overview.md).
// Env PROBES="addr:origword,..." (file vmaddrs, hex). Each hit appends a record to $PROBE_OUT:
//   u64 addr, u64 hit#, u64 x[29], fp, lr, sp, u128 v[32], u8 stack[STK]
//   then u32 nvec and per vector spec (x<r> | s<off> | p<r>+<off> | r<r>+<off> | m<r>+<off>): u64 n, n bytes
#include <signal.h>
#include <sys/mman.h>
#include <pthread.h>
#include <libkern/OSCacheControl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <sys/ucontext.h>
#define STK 0x600
#define MAXP 256
static uintptr_t pbase; static int np; static uint64_t paddr[MAXP], phits[MAXP]; static uint32_t *tramp;
static FILE *pout; static int pvreg[MAXP][4], pvn[MAXP]; static long pmoff[MAXP][4], pmlen[MAXP][4];
static int pwreg[MAXP] = {0}; static long pwoff[MAXP], pwlen[MAXP]; static unsigned char *pokebuf; static long pokelen;
static void handler(int sig, siginfo_t *si, void *uc_) {
  ucontext_t *uc = uc_; struct __darwin_arm_thread_state64 *ss = &uc->uc_mcontext->__ss;
  uintptr_t pc = (uintptr_t)ss->__pc;
  if (pc >= (uintptr_t)tramp && pc < (uintptr_t)tramp + 8 * MAXP) {   // brk #2 in trampoline -> resume
    int i = (pc - (uintptr_t)tramp) / 8; ss->__pc = pbase + paddr[i] - 0x100000000ULL + 4; return; }
  uint64_t a = pc - pbase + 0x100000000ULL;
  for (int i = 0; i < np; i++) if (paddr[i] == a) {
    uint64_t h = phits[i]++;
    if (pwlen[i] && pokebuf && (long)((h + 1) * pwlen[i]) <= pokelen)   // poke: overwrite memory before logging
      memcpy((char*)ss->__x[pwreg[i]] + pwoff[i], pokebuf + h * pwlen[i], pwlen[i]);
    fwrite(&a, 8, 1, pout); fwrite(&h, 8, 1, pout); fwrite(ss->__x, 8, 29, pout);
    uint64_t r[3] = { ss->__fp, ss->__lr, ss->__sp }; fwrite(r, 8, 3, pout);
    fwrite(uc->uc_mcontext->__ns.__v, 16, 32, pout); fwrite((void*)ss->__sp, 1, STK, pout);
    uint32_t nv = pvn[i]; fwrite(&nv, 4, 1, pout);
    for (int k = 0; k < pvn[i]; k++) { int r = pvreg[i][k] & 0xff, dr = pvreg[i][k] >> 8;
      uint64_t *v; int code = pvreg[i][k];
      if (pmlen[i][k]) { uint64_t n = pmlen[i][k]; fwrite(&n, 8, 1, pout); fwrite((char*)ss->__x[pvreg[i][k]] + pmoff[i][k], 1, n, pout); continue; }
      if (code & (1 << 29)) { int rr = code & 0xff, oo = (code >> 8) & 0xfffff;   // 'r<reg>+off': vector at x[reg]+off
        v = (uint64_t*)(ss->__x[rr] + oo);
        if (code & (1 << 28)) { uint64_t n = 64; fwrite(&n, 8, 1, pout); fwrite((void*)v, 1, n, pout); continue; } }  // 'm<reg>+off': 64 raw bytes
      else if (code < 0) { int rr = (-code) & 0xff, oo = (-code) >> 8; v = *(uint64_t**)(ss->__x[rr] + oo); }
      else if (dr) v = (uint64_t*)(((char*)ss->__sp) + dr); else v = (uint64_t*)ss->__x[r];
      uint64_t n = v[1] - v[0]; if (n > (1u << 24)) n = 0; fwrite(&n, 8, 1, pout); fwrite((void*)v[0], 1, n, pout); }
    ss->__pc = (uintptr_t)(tramp + 2 * i); return; }
  fprintf(stderr, "unexpected trap at %#llx\n", (unsigned long long)a); abort();
}
void probe_init(uintptr_t base) {
  const char *s = getenv("PROBES"); if (!s || !*s) return;
  if (getenv("PROBE_POKE")) { FILE *pf = fopen(getenv("PROBE_POKE"), "rb"); if (pf) { fseek(pf, 0, SEEK_END); pokelen = ftell(pf); rewind(pf);
    pokebuf = malloc(pokelen); fread(pokebuf, 1, pokelen, pf); fclose(pf); } }
  pbase = base; pout = fopen(getenv("PROBE_OUT"), "wb");
  tramp = mmap(0, 8 * MAXP, PROT_READ | PROT_WRITE | PROT_EXEC, MAP_PRIVATE | MAP_ANON | MAP_JIT, -1, 0);
  if (tramp == MAP_FAILED) { perror("mmap jit"); exit(1); }
  pthread_jit_write_protect_np(0);
  char *d = strdup(s), *t;
  while ((t = strsep(&d, ","))) { if (!*t) continue; unsigned long long a; unsigned w; char vs[128] = ""; sscanf(t, "%llx:%x:%127s", &a, &w, vs);
    for (char *q = vs, *u; (u = strsep(&q, ";"));) { if (!*u) continue;
      if (u[0] == 'w') {   // w<reg>@<signed hex off>#<hex len>: on hit h, write bytes [h*len, (h+1)*len) of $PROBE_POKE
        pwreg[np] = atoi(u + 1); pwoff[np] = strtol(strchr(u, '@') + 1, 0, 16); pwlen[np] = strtol(strchr(u, '#') + 1, 0, 16); continue; }
      if (u[0] == 'm' && strchr(u, '@')) {   // m<reg>@<signed hex off>#<hex len>: raw memory at x<reg>+off
        int r = atoi(u + 1); long off = strtol(strchr(u, '@') + 1, 0, 16), len = strtol(strchr(u, '#') + 1, 0, 16);
        pmoff[np][pvn[np]] = off; pmlen[np][pvn[np]] = len; pvreg[np][pvn[np]++] = r; continue; }
      pvreg[np][pvn[np]++] = u[0] == 'x' ? atoi(u + 1) : (u[0] == 'r' || u[0] == 'm') ? ((1 << 29) | (u[0] == 'm' ? 1 << 28 : 0) | atoi(u + 1) | ((int)strtol(strchr(u, '+') + 1, 0, 16) << 8)) : u[0] == 'p' ? -(atoi(u + 1) | ((int)strtol(strchr(u, '+') + 1, 0, 16) << 8)) : (int)(strtol(u + 1, 0, 16) << 8); }
    paddr[np] = a; tramp[2 * np] = w; tramp[2 * np + 1] = 0xd4200040; np++; }   // orig ; brk #2
  pthread_jit_write_protect_np(1); sys_icache_invalidate(tramp, 8 * MAXP);
  struct sigaction sa = {0}; sa.sa_sigaction = handler; sa.sa_flags = SA_SIGINFO; sigaction(SIGTRAP, &sa, 0);
}
void probe_fini(void) { if (pout) fclose(pout); }
