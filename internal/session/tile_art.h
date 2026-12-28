#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct { int present,x,y,feature,variety,family,water,lake; } x5_art_cell;

typedef struct { int width,height,wrap_x,wrap_y; x5_art_cell cells[25]; } x5_art_area;
typedef struct { const char *path; int rotation, animated, river_art; } x5_art_model;
int x5_art_read(void*,void*,int,int,x5_art_area*,x5_failure*);
int x5_art_piece(void*,void*,int,int,int,x5_art_model**,int*,x5_failure*);
void x5_art_models_drop(x5_art_model*);
int x5_mark_plot_texture(uintptr_t,int,int);
int x5_rebuild_tile(uintptr_t,int,int);
#ifdef __cplusplus
}
#endif
