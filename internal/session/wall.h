#pragma once
#include "basic.h"
#include <stdint.h>
#include <stddef.h>
#ifdef __cplusplus
class CvCity;
void x5_wall_change(uintptr_t,void*,void*,CvCity*,bool);
extern "C" {
#endif
int x5_replay_wall(void*,void*,uintptr_t,uintptr_t,int32_t,int32_t,x5_failure*);
typedef struct {
    void *entity;
    int32_t graphics,owner,city,x,y,area,width,height,wrap_x,wrap_y,dx[4],dy[4];
} x5_wall_city;
typedef struct {int32_t owner,area;} x5_wall_plot;
int x5_wall_request(uintptr_t,uintptr_t,int,x5_wall_city*,x5_wall_plot*,size_t);
#ifdef __cplusplus
}
#endif
