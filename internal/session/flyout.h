#include "sdk_wide.h"
#pragma once
#include <stddef.h>
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct { const x5_wide* text; size_t length; int marker; } x5_flyout_row;
int x5_flyout_open_v1(void*,void*,void*,void**,size_t*,x5_failure*);
int x5_flyout_row_v1(void*,size_t,x5_flyout_row*);
int x5_flyout_apply_v1(void*,void*,void*,size_t,x5_failure*);
void x5_flyout_drop(void*);
#ifdef __cplusplus
}
#endif
