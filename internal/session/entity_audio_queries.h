#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
enum { X5_EQ_WRAP_X, X5_EQ_WRAP_Y, X5_EQ_WIDTH, X5_EQ_HEIGHT, X5_EQ_PLOT_SIZE, X5_EQ_FOOTSTEP_COUNT };
typedef struct { int32_t integer; float real; } x5_entity_audio_value;
int x5_entity_audio_query_v1(void *, void *, int32_t, x5_entity_audio_value *, x5_failure *);
int x5_entity_footstep_name_v1(void *, void *, int32_t, const char **, x5_failure *);
typedef struct x5_footstep_result {
    int32_t script, on_map, x, y;
    const char *terrain, *feature;
} x5_footstep_result;
int x5_entity_footstep_script_v2(void *, void *, float, float, int32_t, x5_footstep_result *, x5_failure *);
#ifdef __cplusplus
}
#endif
