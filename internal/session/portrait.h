#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    int32_t era,unit,land,air,sea,domain_land,domain_air;
    const char *nif,*shader,*kfm;
    float scale,interface_scale;
} x5_unit_portrait;
typedef struct {
    const char *nif,*kfm,*lsystem;
    float scale,interface_scale;
    int water;
} x5_building_portrait;
enum { X5_INFO_BONUS, X5_INFO_IMPROVEMENT };
typedef struct {
    int32_t show;
    const char *nif,*kfm;
    float scale,interface_scale;
} x5_info_portrait;
int x5_info_portrait_v1(void*,void*,int,int32_t,x5_info_portrait*,x5_failure*);
typedef struct { int kind,project,part,art,axis,event; const char *file,*node; } x5_ship_row;
int x5_ship_request_v1(void*,void*,int32_t,int*,int*,x5_failure*);
int x5_ship_rows_v2(void*,void*,x5_ship_row*,int,x5_failure*);
int x5_building_portrait_v1(void*,void*,int32_t,int,x5_building_portrait*,x5_failure*);
typedef struct { int32_t active,alternate,civilizations; } x5_portrait_context;
int x5_portrait_context_v1(void*,void*,x5_portrait_context*,x5_failure*);
int x5_async_draw_v1(void*,void*,uint16_t,uint16_t*,x5_failure*);
int x5_portrait_primary_v1(void*,void*,int,int,int32_t*,x5_failure*);
enum { X5_PORTRAIT_LIVE_UNIT, X5_PORTRAIT_UNIT_TYPE };
int x5_unit_portrait_v1(void*,void*,int,int32_t,int32_t,x5_unit_portrait*,x5_failure*);
#ifdef __cplusplus
}
#endif
