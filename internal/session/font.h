#include "sdk_wide.h"
#pragma once
#include "text.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct { const x5_wide *key,*value;size_t key_size,value_size; } x5_font_tag;
int x5_info_color_v1(void*,void*,int,float*,x5_failure*);
int x5_max_font_symbols_v1(void*,void*,int*,x5_failure*);
int x5_text_mgr_initialize_v1(void*,void*,x5_failure*);
int x5_text_mgr_deinitialize_v1(void*,void*,x5_failure*);
int x5_assign_fonts_v1(void*,void*,int,int,x5_failure*);
int x5_translator_tags_v1(void*,void*,uintptr_t,x5_failure*);
typedef struct {const x5_wide *data;size_t size;} x5_font_text;
typedef struct {x5_font_text opening,closing,replacement;} x5_font_links;
int x5_store_tags(uintptr_t,x5_font_tag*,size_t,x5_font_links);
int x5_font_symbol(uintptr_t,int,int,int);
#ifdef __cplusplus
}
#endif
