#pragma once
#include "bridge.h"
#ifdef __cplusplus
class CvPlot;
class CvUnit;
CvPlot* x5_current_look_at_plot(uintptr_t,void*,void*);
void x5_center_unit_camera(uintptr_t,void*,void*,CvUnit*);
class NiPoint3;
bool x5_city_offset(void*,void*,int,NiPoint3&);
void x5_look_at_point(uintptr_t,void*,void*,NiPoint3,bool,const NiPoint3* direction=nullptr,bool zoom=false);
void x5_look_at_selection(uintptr_t,void*,void*,CvPlot*,bool);
extern "C" {
#endif
enum { X5_CAM_ORTHO = 1, X5_CAM_FLY, X5_CAM_SATELLITE, X5_CAM_MOUSE_FLY, X5_CAM_CYCLE_FLY };
int x5_camera_turn_v1(uintptr_t, int, float);
int x5_camera_control_v1(uintptr_t, int, int);
typedef struct { void *entity; int owner, id, mode; } x5_city_focus;
int x5_city_focus_v1(void *module,void *base,int id,x5_city_focus *out,x5_failure *error);
typedef struct { float plot_size; int round, force_smallest; } x5_camera_map_settings;
typedef struct { const char *texture; int count, visible, blend; } x5_camera_overlay;
int x5_camera_overlay_v1(void*,void*,int,x5_camera_overlay*,x5_failure*);
int x5_camera_map_v1(void*, void*, int, x5_camera_map_settings*, x5_failure*);
int x5_selection_cycle_v1(void*,void*,int*,x5_failure*);
int x5_selection_camera_dirty_v1(void*,void*,x5_failure*);
int x5_minimap_look_at(uintptr_t,void*,void*,float,float,float,int,x5_failure*);
int x5_current_camera_xy(uintptr_t,float*,float*);
void x5_release_battle_camera(uintptr_t);
void x5_camera_battle_target(uintptr_t,int,int,float,float,float,float,float,void*,int);
typedef struct { float x, y, z; } x5_camera_direction;
int x5_camera_direction_fields_v1(void*,x5_camera_direction*);
int x5_camera_num_directions_v1(void*,void*,int*,x5_failure*);
void x5_camera_target(uintptr_t,int,int,int,int,int,float,float,float,float,float);
#ifdef __cplusplus
}
#endif
