#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  int32_t owner, water;
  void *river;
} x5_culture_cell;
int x5_culture_cells(void *, void *, int, int, int, x5_culture_cell *, size_t,
                     x5_failure *);
#ifdef __cplusplus
}
#endif
