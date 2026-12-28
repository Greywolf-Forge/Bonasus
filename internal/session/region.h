#pragma once
#include "relief.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  x5_relief_plot corners[4];
  void *symbol;
  unsigned present;
} x5_patch_source;
int x5_region_source(void *, void *, int, int, int, int, x5_patch_source *,
                     size_t, x5_failure *);
int x5_rebuild_region(uintptr_t, int, int, int, int, int);
#ifdef __cplusplus
}
#endif
