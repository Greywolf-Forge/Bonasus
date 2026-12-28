#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
int x5_main_menu_sound(void *,void *,int32_t,char **,x5_failure *);
enum { X5_MENU_SCENE, X5_MENU_LOADING, X5_MENU_NEW_LOADING };
int x5_main_menu_graphic(void *, void *, int32_t, int, const char **, int *, x5_failure *);
int x5_loading_hint_count(void *, void *, int32_t *, x5_failure *);
int x5_loading_hint_key(void *, void *, int32_t, const x5_wide **, size_t *, x5_failure *);
int x5_random_slide_count(void *, void *, int32_t *, x5_failure *);
int x5_random_slide_path(void *, void *, int32_t, const char **, x5_failure *);
int x5_slide_count(void *, void *, int32_t *, x5_failure *);
int x5_slide_row(void *, void *, int32_t, const char **, const char **, float *, x5_failure *);
int x5_graph_sources(void *, void *, const char **, int32_t *, int32_t *, x5_failure *);
int x5_interface_graphic(void *, void *, const char *, const char **, x5_failure *);
#ifdef __cplusplus
}
#endif
