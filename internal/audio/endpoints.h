// SPDX-License-Identifier: MIT
#pragma once
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif

typedef struct x5_endpoints x5_endpoints;
typedef struct {
    const uint16_t *id, *description;
    uint32_t id_units, description_units;
    int32_t is_default;
} x5_endpoint;

int32_t x5_audio_default_render(void);
int32_t x5_audio_endpoints(x5_endpoints **out);
uint32_t x5_audio_count(const x5_endpoints *, int32_t capture);
void x5_audio_endpoint(const x5_endpoints *, int32_t capture, uint32_t i, x5_endpoint *);
void x5_audio_release_endpoints(x5_endpoints *);

#ifdef __cplusplus
}
#endif
