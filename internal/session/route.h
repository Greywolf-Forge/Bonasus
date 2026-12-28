#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  int type, animated;
  const char *path, *late, *connect, *model, *turns;
} x5_route_row;
int x5_route_counts(void *, void *, int *, int *, x5_failure *);
int x5_route_definition(void *, void *, int, x5_route_row *, x5_failure *);
typedef struct {
  void *holder;
  int late;
  float bias;
  int adjacent[8], crossing[8];
} x5_route_plot;
int x5_route_observe(void *, void *, int, int, int, x5_route_plot *,
                     x5_failure *);
#ifdef __cplusplus
}
#endif
