#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    int32_t subtype, original, order, visible, is_control;
    int32_t key, priority, alt_key, alt_priority, modifiers, alt_modifiers;
    const char *type;
} x5_action_info;
int x5_key_code(void *, void *, const char *, int *, x5_failure *);
int x5_action_catalog(void *, void *, int count, x5_action_info *, x5_failure *);
int x5_invoke_action(void *, void *, int index, int execute, void *plot, int visible, int cached, int *,
                     x5_failure *);
#ifdef __cplusplus
}
#endif
