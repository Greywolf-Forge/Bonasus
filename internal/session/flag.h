#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  int32_t era, eras, palette, primary, secondary, white_index;
  int white;
  void *storage;
  const x5_wide *decal;
  size_t length;
} x5_flag_palette;
int x5_flag_appearance(void *, void *, int32_t, x5_flag_palette *,
                       x5_failure *);
int x5_flag_art(void *, void *, int32_t, x5_flag_palette *, x5_failure *);
void x5_flag_release(void *);
#ifdef __cplusplus
}
#endif
