#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
enum x5_selection_call { X5_S_LIST=1,X5_S_HEAD,X5_S_NEXT,X5_S_AT,X5_S_CLEAR_CITIES,
 X5_S_CLEAR,X5_S_PRE,X5_S_POST,X5_S_INSERT,X5_S_REMOVE,X5_S_DIRTY,X5_S_MIRRORS,X5_S_SELECT,X5_S_FOUND,X5_S_LAST_GET,X5_S_LAST_SET };
enum x5_native_selection_call { X5_N_CREATE=1,X5_N_DESTROY,X5_N_HEAD,X5_N_NEXT,X5_N_AT,
 X5_N_CLEAR,X5_N_BUSY,X5_N_REMOVE,X5_N_ADD,X5_N_NOTIFY,X5_N_EVENT,X5_N_READ,X5_N_MIRRORS,
 X5_N_SELECT,X5_N_DELTA,X5_N_UPDATE_SYMBOLS,X5_N_FOUND,X5_N_ORIGINAL,X5_N_COUNT_TYPE,
 X5_N_JOIN_GROUP,X5_N_SOUND_ID,X5_N_UNIT_ID,X5_N_RESOLVE_ID, X5_N_FIND_NODE,X5_N_DELETE_NODE,X5_N_DEFENSE,X5_N_RESET,X5_N_RESET_PATH,X5_N_ENTITY };
enum x5_selection_flags { X5_SF_CLEAR=1,X5_SF_TOGGLE=2,X5_SF_GROUP=4,X5_SF_SOUND=8,X5_SF_MINIMAL=16 };
typedef struct {int32_t owner,id;void *entity;} x5_sel_unit;
typedef struct {int32_t owner,id;} x5_sel_id;
typedef struct {void *ptr;x5_sel_id identity;int32_t value;size_t count;x5_sel_unit *units;} x5_sel_result;
int x5_native_selection_v1(void*,void*,void*,int,void*,int,x5_sel_result*,x5_failure*);
int x5_has_selected_city(uintptr_t,int32_t,int32_t);
void *x5_original_plot(uintptr_t,int *);
void x5_selection_dirty(uintptr_t,int);
uintptr_t x5_selection_call(uintptr_t,int,void*,int);
#ifdef __cplusplus
}
#endif
