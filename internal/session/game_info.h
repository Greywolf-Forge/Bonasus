#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
char *x5_game_digest_v1(char *);
int32_t x5_effective_level_v1(uintptr_t, void *, void *);
void x5_set_level_v1(uintptr_t, void *, void *, int32_t);
int x5_game_pointer_v1(void *, void *, int *, x5_failure *);
void x5_send_game_info_v1(uintptr_t, x5_wide *, size_t, x5_wide *, size_t);
int x5_apply_game_info_v1(void *, void *, const x5_wide *, size_t,
                          const x5_wide *, size_t, x5_failure *);
#ifdef __cplusplus
}
#endif
