#include "sdk_wide.h"
#pragma once
#include <stddef.h>
#include <stdint.h>
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct { int32_t id; const char* lsystem; } x5_city_building;
typedef struct {
    void* owner;
    const x5_city_building* buildings;
    size_t count;
    const x5_wide* name;
    size_t name_units;
    int32_t generics, era, style;
} x5_city_objects;
int x5_city_objects_v1(void*,void*,uintptr_t,x5_city_objects*,x5_failure*);
typedef struct { int32_t x, y; float px, py, weight; } x5_aqueduct_plot;
typedef struct {
    int32_t x, y;
    const x5_aqueduct_plot* plots;
    size_t count;
    void* owner;
} x5_aqueduct_sources;
int x5_city_aqueduct_v1(void*,void*,uintptr_t,int32_t,int,x5_aqueduct_sources*,x5_failure*);
void x5_city_aqueduct_drop(void*);
typedef struct { float x, y; } x5_wall_xy;
typedef struct { const char *path; int32_t first, count; } x5_wall_route;
typedef struct {
    int32_t leaf_size, leaf_margin, wonder;
    float cell, tolerance, angle, edge, indent_angle, indent_depth, dip, corner;
    float width, outset, max_outset, clearance, skew, compensate, turn;
    const char *gate_art, *empty_art;
    const x5_wall_route *routes;
    size_t route_count;
    const float *coordinates;
    size_t coordinate_count;
} x5_wall_outline;
int x5_wall_outline_v1(void*,void*,x5_wall_outline*,x5_failure*);
typedef struct { int32_t x,y,home; float px,py; void* symbol; } x5_wall_road;
typedef struct { void* owner; const x5_wall_road* roads; size_t count; int has_wonder; } x5_wall_nearby;
int x5_wall_nearby_v1(void*,void*,uintptr_t,int32_t,x5_wall_nearby*,x5_failure*);
void x5_wall_nearby_drop(void*);
typedef struct {
    const char* active_era;
    x5_wall_xy* points;
    size_t count;
    int overridden;
} x5_city_wall;
int x5_city_wall_v1(void*,void*,uintptr_t,x5_city_wall*,x5_failure*);
void x5_city_wall_drop(x5_wall_xy*);
int x5_city_layout_plot_v1(void*,void*,uintptr_t,uintptr_t*,x5_failure*);
int x5_city_visibility_priority_v1(void*,void*,uintptr_t,int32_t,float*,x5_failure*);
typedef struct { const char *nif, *kfm; float scale; uint8_t animated; } x5_city_art;
int x5_city_building_model_v1(void*,void*,uintptr_t,int32_t,x5_city_art*,x5_failure*);
void x5_city_objects_drop(void*);
typedef struct {void* owner;const uintptr_t* ids; size_t count;} x5_dirty_cities;
int x5_dirty_cities_v1(void*,void*,x5_dirty_cities*,x5_failure*);
void x5_dirty_cities_drop(void*);
int x5_city_layout_finish_v1(void*,void*,uintptr_t,x5_failure*);
#ifdef __cplusplus
}
#endif
