#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct { int32_t turn, players, victories, custom_options; } x5_init_summary;
int x5_read_saved_init_v1(void *module,void *base,uintptr_t owner,x5_init_summary *result,x5_failure *diag);
int x5_write_active_init_v1(void *module,void *base,uintptr_t owner,x5_failure *diag);
int x5_write_save_bytes(uintptr_t owner,void *data,size_t size,int booleans);
int x5_write_save_text(uintptr_t owner,void *data,size_t count,int wide,uint32_t *units);
int x5_save_bytes(uintptr_t owner,void *dest,size_t size,int booleans);
int x5_save_string(uintptr_t owner,int wide,void **data,size_t *count,uint32_t *units);
int x5_save_map_name(uintptr_t owner,x5_wide *data,size_t count);
int x5_save_wide_field(uintptr_t owner,x5_wide *data,size_t count);
#ifdef __cplusplus
}
#endif
