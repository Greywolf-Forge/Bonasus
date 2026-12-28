#pragma once
#include "window.h"
#include <stdint.h>
typedef struct x5_rich_line_geometry {
    int32_t start, end;
    double offset, height, width;
} x5_rich_line_geometry;
#ifdef __cplusplus
extern "C" {
#endif

int x5_rich_line_read(x5_window *, uint64_t, int64_t, x5_rich_line_geometry *, x5_win_error *);

#ifdef __cplusplus
}
#endif
