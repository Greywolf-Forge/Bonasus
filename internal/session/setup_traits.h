#pragma once
#include "widget_help.h"
#ifdef __cplusplus
extern "C" {
#endif
int x5_civ_list_label_v1(void *, void *, int civilization, const x5_wide **, size_t *, x5_failure *);
int x5_civ_selection_help_v1(void *, void *, int leader, int civilization, x5_help_result *, x5_failure *);
int x5_leader_menu_art(void *, void *, int, const char **, const char **, x5_failure *);
int x5_leader_short_traits_v1(void *, void *, int, x5_help_result *, x5_failure *);
#ifdef __cplusplus
}
#endif
