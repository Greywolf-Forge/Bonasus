#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
int x5_number_assign_v1(void *,void *,int32_t,x5_failure *);
int x5_number_next_v1(void *,void *,int,int *,void **,int32_t *,x5_failure *);
int x5_number_select_v1(void *,void *,void *,x5_failure *);
int x5_number_look_v1(void *,void *,x5_failure *);
int x5_cycle_cities_v1(void *,void *,int,x5_failure *);
typedef struct {
    void *city;
    int32_t unit, destination, x, y;
    float origin[3];
} x5_direction_target;
int x5_direction_target_v1(void *,void *,int32_t,int,x5_direction_target *,x5_failure *);
int x5_build_queue_read_v1(void *,void *,void *,uintptr_t,x5_failure *);
void x5_build_queue_item_v1(uintptr_t,char *,size_t);
int x5_build_queue_clear_v1(void *,void *,x5_failure *);
int x5_build_queue_load_v1(void *,void *,const char *,x5_failure *);
#ifdef __cplusplus
}
#endif
