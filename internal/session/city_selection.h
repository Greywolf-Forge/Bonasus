#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
enum x5_city_change { X5_CITY_OPEN=1, X5_CITY_APPEND, X5_CITY_CLEAR, X5_CITY_LOOK_AT };
enum x5_city_sdk { X5_CS_LOOKUP=1, X5_CS_IDENTIFY, X5_CS_MARK, X5_CS_UPDATE, X5_CS_SYMBOLS, X5_CS_LOOK };
typedef struct { int32_t owner,id; void *ptr; } x5_city_ref;
typedef struct { x5_city_ref city; const x5_wide *name; size_t size; } x5_named_city;
int x5_numeric_city_slots_v1(void*,void*,void**,const x5_named_city**,size_t*,x5_failure*);
void x5_numeric_city_slots_drop(void*);
void x5_change_city(uintptr_t,int,void*,int);
int x5_city_sdk_v1(void*,void*,int,x5_city_ref*,int,x5_failure*);
int x5_city_look_at_v1(void*,void*,float,float,x5_city_ref*,x5_failure*);
typedef struct {float distance,turn; int no_pitch;} x5_camera_city_settings;
int x5_camera_city_settings_v1(void*,void*,x5_camera_city_settings*,x5_failure*);
#ifdef __cplusplus
}
#endif
