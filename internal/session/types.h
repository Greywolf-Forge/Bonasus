#pragma once
#include "bridge.h"
#include <stddef.h>

#ifdef __cplusplus
extern "C" {
#endif


typedef struct { const void *items; int32_t count; } x5_sdk_strings;
typedef struct {
    x5_sdk_strings footsteps, footstep_tags, art_styles, flavors;
} x5_global_types;
typedef struct {int32_t functions, contacts, diplomacy_power, automation, directions;} x5_enum_capacity;
x5_enum_capacity x5_enum_capacity_v1(void);
int x5_global_types_unowned_v1(void *module, void *base, x5_failure *error);
int x5_load_global_types_v1(void *module, void *base, x5_global_types *out, x5_failure *error);
int x5_sdk_string_view_v1(x5_sdk_strings items, int32_t index, const char **bytes, size_t *size);
#ifdef __cplusplus
}
#endif
