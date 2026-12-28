#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
int x5_globe_option_name_v1(void *, void *, int, int, uintptr_t, x5_failure *);
void x5_globe_option_text(uintptr_t, x5_wide *, size_t);
#ifdef __cplusplus
}
#endif
