#pragma once
#include <stdint.h>
#include "bridge.h"
#ifdef __cplusplus
class NiPoint3;
void x5_trigger(uintptr_t,void*,void*,int,const NiPoint3&,float);
extern "C" {
#endif
typedef struct {
    const char *type, *path;
    int id;
    float scale, update_rate;
    int projectile, valid;
} x5_effect_info;
int x5_named_effect_info(void*,void*,const char*,x5_effect_info*,x5_failure*);

typedef struct { int id, projectile, sticky; } x5_animation_effect_selection;
int x5_animation_effect_lookup(void*,void*,const char*,x5_animation_effect_selection*,x5_failure*);
int x5_checked_animation_effect_lookup(void*,void*,const char*,x5_animation_effect_selection*,int*,x5_failure*);
typedef struct { float speed, arc; } x5_projectile_info;
int x5_projectile_info_by_id(void*,void*,int,x5_projectile_info*,x5_failure*);
int x5_effect_sticky_by_id(void*,void*,int,int*,x5_failure*);
int x5_effect_info_by_id(void*,void*,int,x5_effect_info*,x5_failure*);
int x5_graphics_option(uintptr_t,int);
int x5_effect_emit(uintptr_t,int,char*,char*,float,float,int,float,float,float,float);
#ifdef __cplusplus
}
#endif
