// SPDX-License-Identifier: MIT
#pragma once
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif

typedef struct x5_xaudio x5_xaudio;
typedef struct x5_voice x5_voice;
typedef struct {
    uint64_t played, submitted, active;
    uint32_t queued, writable;
    int32_t paused;
} x5_progress;

int32_t x5_xaudio_open(x5_xaudio **out, int32_t *stereo);
int32_t x5_xaudio_check(x5_xaudio *device);
void x5_xaudio_close(x5_xaudio *device);
int32_t x5_voice_open(x5_xaudio *device, uint32_t rate, uint32_t channels, int32_t floating,
                      float gain, int32_t paused, x5_voice **out);
int32_t x5_voice_check(x5_voice *voice, int32_t submit, x5_progress *out);
int32_t x5_voice_write(x5_voice *voice, const void *data, uint32_t bytes);
int32_t x5_voice_pause(x5_voice *voice, int32_t paused);
int32_t x5_voice_gain(x5_voice *voice, float gain);
void x5_voice_close(x5_voice *voice);

#ifdef __cplusplus
}
#endif
