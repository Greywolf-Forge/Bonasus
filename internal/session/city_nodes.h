#pragma once
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
int x5_city_list_append(void**,int32_t,int32_t);
void x5_city_list_clear(void*);
void x5_city_list_delete(void*);
int x5_city_list_length(void*);
void* x5_city_list_head(void*);
void* x5_city_list_next(void*,void*);
void* x5_city_list_find(void*,int32_t,int32_t);
void x5_city_list_remove(void*,void*);
void x5_city_node_id(void*,int32_t*,int32_t*);
void* x5_selected_city_node(uintptr_t,void*);
#ifdef __cplusplus
}
#endif
