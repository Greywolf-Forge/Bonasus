#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    const x5_wide *data;
    size_t count;
    void *storage;
} x5_help_result;
int x5_screen_help_v2(void *, void *, int, int, int, int, int, void *, void *, x5_help_result *, x5_failure *);
int x5_minimized_popup_help_v1(void *, void *, void *, const x5_help_result *, x5_failure *);
void x5_screen_help_free(void *);
int x5_help_dirty_bit(void);
#ifdef __cplusplus
}
#endif
