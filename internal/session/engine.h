#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
class CvDLLEngineIFaceBase;
CvDLLEngineIFaceBase *x5_engine_new(uintptr_t,void*,void*);
void x5_engine_delete(CvDLLEngineIFaceBase *);
extern "C" {
#endif
int x5_engine_selection_lifetime(uintptr_t,int);
int x5_engine_camera_locked_v1(uintptr_t);
int x5_engine_height(uintptr_t,float,float,float,int,float*);
int x5_engine_autosave(uintptr_t, int);
int x5_engine_save_as_v1(uintptr_t, char *, size_t, int32_t);
int x5_engine_turn(uintptr_t);
int x5_engine_scene_v1(void *,void *,int *,x5_failure *);
int x5_engine_dirty(uintptr_t, int32_t, int, int);
typedef struct {
    int32_t turn, slice, has_units, multiplayer;
} x5_save_moment;
int x5_save_moment_v1(void *, void *, x5_save_moment *, x5_failure *);
typedef struct {
    x5_wide *data;
    size_t timer, center;
} x5_hud_status;
int x5_hud_status_v1(void *, void *, x5_hud_status *, x5_failure *);
int x5_turn_date_v1(void *, void *, int32_t, int, x5_wide **, size_t *, x5_failure *);
#ifdef __cplusplus
}
#endif
