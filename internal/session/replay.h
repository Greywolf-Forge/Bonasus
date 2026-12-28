#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  int width, height, first, last, players, active, read;
} x5_replay_summary;
int x5_hof_scan(uintptr_t,void*,const char*);
int x5_hof_collect(uintptr_t,void*);
int x5_engine_replay(uintptr_t, int);
uint64_t x5_replay_generation(void);
unsigned char *x5_replay_pixels(uintptr_t);
int x5_replay_identity(void *, void *, int, int *, int *, x5_wide **, size_t *,
                       x5_failure *);
int x5_replay_size(void *, void *, int *, x5_failure *);
int x5_read_replay(void *, void *, uintptr_t, const uint8_t *, size_t,
                   x5_replay_summary *, void*,x5_failure *);
int x5_write_replay(void *, void *, uintptr_t, uintptr_t, int, uint8_t *,
                    size_t, x5_replay_summary *, x5_failure *);
#ifdef __cplusplus
}
#endif
