#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct x5_art x5_art;
typedef struct { const char *family; size_t count; } x5_art_family;
typedef struct { const char *tag, *nif, *kfm; int32_t action, selection, patrol; } x5_unit_art;
typedef struct {
    const x5_art_family *families;
    size_t family_count;
    const x5_unit_art *units;
    size_t unit_count;
    const char *theme_path;
} x5_art_view;
x5_art *x5_art_init_v1(void *, void *, x5_failure *);
int x5_art_load_v1(x5_art *, x5_failure *);
int x5_art_build_v1(x5_art *, x5_art_view *, x5_failure *);
int x5_art_close_v1(x5_art *, x5_failure *);
#ifdef __cplusplus
}
#endif
