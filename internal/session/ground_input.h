#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
class CvPlot;
class NiPoint3;
CvPlot *x5_ground_pick(uintptr_t, void *, void *, int, int, NiPoint3 &);
extern "C" {
#endif
typedef struct {
    int width, height, has_point;
    float grid_x, grid_y, point[3];
} x5_ground_hit;
void x5_receive_ping_v1(uintptr_t, int, int, int);
int x5_active_plot_revealed_v1(void *, void *, void *, int *, x5_failure *);
int x5_can_pick_plot_v1(void *, void *, void *, int32_t *, x5_failure *);
int x5_report_picked_plot_v1(void *, void *, void *, x5_failure *);
int x5_project_ground(uintptr_t, int, int, x5_ground_hit *);
typedef struct { void *plot, *center, *city; int x, y, selectable_city, right_menu, selection_plot; float point[3]; } x5_pointer_hit;
enum x5_city_plot_pick { X5_CITY_PLOT_LEFT, X5_CITY_PLOT_DOUBLE, X5_CITY_PLOT_RIGHT, X5_CITY_RALLY };
int x5_pointer_focus(void*,void*,int*,x5_failure*);
int x5_pointer_city_plot(void*,void*,int,void*,void*,int,int,int,x5_failure*);
int x5_mode_info(void*,void*,int,int*,int*,x5_failure*);
int x5_mode_pick(uintptr_t,void*,void*,int,int,void**,x5_failure*);
int x5_mode_allows(void*,void*,void*,int,void*,int*,x5_failure*);
int x5_mode_send(void*,void*,int,int,int,int,x5_failure*);
int x5_plot_xy(void*,void*,void*,int32_t*,int32_t*,x5_failure*);
void* x5_hover_plot(uintptr_t);
int x5_report_mouse(void *,void *,int,int,int,int *,x5_failure *);
int x5_pointer_city(void *,void *,uintptr_t,void **,x5_failure *);
int x5_pointer_select_city(void *,void *,void *,int,int,int,int *,x5_failure *);
int x5_pointer_pick(uintptr_t,void *,void *,int,int,int,x5_pointer_hit *,x5_failure *);
int x5_pointer_select(void *,void *,void *,int,int,x5_failure *);
int x5_pointer_look(uintptr_t,void *,void *,float,float,float,x5_failure *);
int x5_pointer_cancel(void *,void *,x5_failure *);
typedef struct {int x,y,turn,start,numbered,hostile,valid;} x5_waypoint;
typedef struct {x5_waypoint *path;size_t count;} x5_interface_path;
int x5_pointer_path(void *,void *,void *,void *,x5_interface_path *,x5_failure *);
int x5_pointer_flag(void *,void *,void *,x5_failure *);
int x5_path_marker(void *,void *,int,int,void **,x5_failure *);
int x5_pointer_report_goto(void *,void *,void *,x5_failure *);
void *x5_goto_plot(uintptr_t,int);
int x5_input_screen(uintptr_t,size_t,int32_t *);
int x5_escape_prefix(void*,void*,int*,x5_failure*);
int x5_report_key(void *, void *, int, int, int, int, int *, x5_failure *);
#ifdef __cplusplus
}
#endif
