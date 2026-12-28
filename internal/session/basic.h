#ifndef X5_SESSION_BASIC_H
#define X5_SESSION_BASIC_H
#include "sdk_wide.h"
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif

typedef struct { const char *type; const x5_wide *text; size_t text_count; int32_t default_value; } x5_basic_row;
typedef struct { x5_basic_row *items; int32_t count; } x5_info_types;
typedef struct { x5_info_types terrains, technologies; int32_t playable, ai_playable; } x5_pre_menu;
int x5_build_feature_v1(void *,void *,char *,char *,const char **,int32_t *,x5_failure *);
int x5_finish_pre_menu_v1(void *, void *, x5_failure *);
int x5_load_pre_menu_v1(void *, void *, x5_pre_menu *, x5_failure *);
int x5_basic_family_v1(void *,void *,const char *,x5_info_types *,x5_failure *);
int x5_load_basic_v1(void *, void *, x5_failure *);
int x5_player_options_v1(void *, void *, x5_info_types *, x5_failure *);
int x5_graphic_options_v1(void *, void *, x5_info_types *, x5_failure *);
void x5_pfl_schema_v1(int32_t *);
int x5_option_counts_v1(void *,void *,int32_t *,x5_failure *);
void x5_free_info_rows_v1(x5_info_types *);
#ifdef __cplusplus
}
#endif

#endif
