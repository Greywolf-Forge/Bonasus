#pragma once
#include <stdint.h>
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct x5_bink x5_bink;
typedef struct {
    int width, height, fps_num, fps_den, track_count;
    int64_t frames, duration_ns;
} x5_bink_info;
typedef struct { int stream, id, rate, channels; } x5_bink_track;
typedef struct {
    int kind;
    int64_t pts_ns;
    const uint8_t *rgba;
    const float *stereo;
    size_t count;
} x5_bink_sample;
x5_bink *x5_bink_create(uintptr_t, int64_t);
int x5_bink_open(x5_bink *, int, int, x5_bink_info *);
x5_bink_track x5_bink_audio_track(x5_bink *, int);
int x5_bink_next(x5_bink *, x5_bink_sample *);
void x5_bink_cancel(x5_bink *);
const char *x5_bink_error(x5_bink *);
void x5_bink_destroy(x5_bink *);
#ifdef __cplusplus
}
#endif
