#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
enum {X5_HUDQ_RETURN,X5_HUDQ_WAIT_OTHERS,X5_HUDQ_END,X5_HUDQ_WAIT_YOU,X5_HUDQ_END_BUTTON,X5_HUDQ_FLAG,X5_HUDQ_UNIT_MODEL,X5_HUDQ_RESEARCH,X5_HUDQ_END_STATE,X5_HUDQ_HIGHLIGHT,X5_HUDQ_MIRRORS,X5_HUDQ_ORDER_COUNT,X5_HUDQ_ORDER_KIND,X5_HUDQ_ORDER_DATA1,X5_HUDQ_ORDER_SAVE,X5_HUDQ_PREPARE_ACTIONS};
int x5_flash_domain(void*,void*,int32_t*,x5_failure*);
int x5_flash_contact(uintptr_t,void*,void*,int32_t,x5_failure*);
int x5_hud_sdk_query(void*,void*,int,int32_t,int32_t*,x5_failure*);
#ifdef __cplusplus
}
#endif
