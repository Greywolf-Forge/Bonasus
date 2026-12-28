#pragma once
#include "basic.h"
#ifdef __cplusplus
extern "C" {
#endif
const char *x5_post_keys_v1(void);
int x5_actions_pre_menu_v1(void);
int x5_post_symbol_v1(void *,void *,char *,const char **,int32_t *,x5_failure *);
int x5_apply_post_defines_v1(void *,void *,x5_failure *);
int x5_landscape_v1(void *,void *,x5_info_types *,x5_failure *);
int x5_post_menu_v1(void *,void *,x5_info_types *,int32_t *,x5_failure *);
#ifdef __cplusplus
}
#endif
