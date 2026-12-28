#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  int index;
  const char *type, *path;
} x5_cursor_art;
int x5_cursor_turn_v1(void *, void *, int *, int *, int *, x5_failure *);
int x5_cursor_v1(void *, void *, const char *, int, x5_cursor_art *,
                 x5_failure *);
#ifdef __cplusplus
}
#endif
