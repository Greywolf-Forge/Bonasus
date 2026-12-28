#pragma once
#include "window.h"
#ifdef __cplusplus
extern "C" {
#endif

typedef struct x5_source_onscreen_lease x5_source_onscreen_lease;
typedef struct {
    uint64_t root_object, viewport, texture_object, texture;
    int64_t width, height;
    int32_t backend;
} x5_source_onscreen_color_v1;

int x5_source_onscreen_color_v1_acquire(x5_window *, x5_source_onscreen_lease **,
                                      x5_source_onscreen_color_v1 *, x5_win_error *);
int x5_source_onscreen_color_v1_observe(x5_window *, x5_source_onscreen_lease *,
                                      x5_source_onscreen_color_v1 *, x5_win_error *);
int x5_source_onscreen_color_v1_release(x5_window *, x5_source_onscreen_lease *, x5_win_error *);

#ifdef __cplusplus
}
#endif
