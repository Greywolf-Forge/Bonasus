#include "sdk_wide.h"
#pragma once
#include <stddef.h>
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
int x5_game_text_v1(void *module,void *base,int32_t language,x5_failure *fail);
int x5_text_finish_enabled_v1(void *module,void *base,int32_t *out,x5_failure *fail);
int x5_object_text(uintptr_t owner,x5_wide *key,size_t size,uint32_t form,int no_subs,x5_wide **out,size_t *length);
int x5_num_forms(uintptr_t owner,x5_wide *key,size_t size,uint32_t *out);
void x5_text_reject(uintptr_t owner,char *reason);
typedef struct {uint32_t kind, flags; int32_t value; const void *data; uint64_t length;} x5_text_arg;
int x5_text_format(uintptr_t owner,x5_wide *key,size_t key_size,x5_text_arg *args,size_t argc,uint32_t flags,uint64_t limit,x5_wide **output,size_t *length);
int32_t x5_text_language(uintptr_t token);
void x5_text_set_language(uintptr_t token,int32_t language);
int x5_text_language_count_v1(void*,void*,int32_t*,x5_failure*);
int x5_text_infos_reset_v1(void*,void*,x5_failure*);
int x5_text_add(uintptr_t token,char *key,x5_wide *value,size_t value_size,x5_wide *gender,size_t gender_size,x5_wide *plural,size_t plural_size);
#ifdef __cplusplus
}
#endif
