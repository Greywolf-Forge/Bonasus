#pragma once
#include "window.h"
#include <stddef.h>
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
int x5_capture_ready(x5_window*,void*,int*,x5_win_error*);
typedef struct {
    const uint8_t *pixels;
    size_t length;
    int source_format, format;
    void *storage;
} x5_capture_plane;
int x5_capture_pixels(x5_window*,void*,int,int,x5_capture_plane*,x5_win_error*);
void x5_capture_drop(x5_capture_plane*);
#ifdef __cplusplus
}
#endif
