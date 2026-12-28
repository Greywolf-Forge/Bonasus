#pragma once
#include "bridge.h"
#include "unit_sub_queries.h"
#ifdef __cplusplus
extern "C" {
#endif
int x5_entity_pick_debug(void *, void *, int32_t *, x5_failure *);
int x5_entity_pick_unit_allowed(void *, void *, x5_unit_query_owner, int32_t *, x5_failure *);
int x5_interface_pointer_right_menu(void *, void *, int32_t *, x5_failure *);
int x5_interface_pointer_goto_mode(void *, void *, int32_t, int32_t *, x5_failure *);
#ifdef __cplusplus
}
#endif
