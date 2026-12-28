#pragma once
#include <stdint.h>
#include <stddef.h>
#include "bridge.h"
#ifdef __cplusplus
class CvDLLEntityIFaceBase;
class CvDLLPlotBuilderIFaceBase;
CvDLLPlotBuilderIFaceBase *x5_plotbuilder_iface(CvDLLEntityIFaceBase*);
CvDLLEntityIFaceBase *x5_entities_new(uintptr_t host,void *module,void *base);
void x5_entities_delete(CvDLLEntityIFaceBase *iface);
extern "C" {
#endif
enum {X5_CITY=1,X5_UNIT,X5_PLOT_PARENT,X5_PLOT_GROUND};
enum {X5_E_SELECTED=1,X5_E_VISIBLE,X5_E_POSITION,X5_E_PROMOTION,X5_E_ENEMY,
      X5_E_PROMOTION_LAYERS,X5_E_SIEGE_SET,X5_E_SIEGE_GET,X5_E_RIVER_NULL,X5_E_REMOVE,X5_E_SELECTION_MISSION,X5_E_GRAPHIC_ERA,X5_E_SETUP};
enum {X5_M_NOTIFY=1,X5_M_MOVE,X5_M_QUEUE,X5_M_EXECUTE,X5_M_CANCEL_BATTLE,X5_M_DEFINITION};
enum {X5_A_PLAY=1,X5_A_STOP_SEQUENCE,X5_A_STOP};
void x5_entity_animation(uintptr_t,void*,int,uint32_t,float,int,int32_t,float,float);
void x5_entity_add(uintptr_t,void*,uint32_t);
typedef struct { int32_t owner,id,x,y,group,timer,busy,waiting,build,build_mission,build_event,idle,fortify,build_order; } x5_motion_source;
void x5_entity_motion(uintptr_t,void*,int,int,int,int,float,int);
int x5_entity_source_v1(void*,void*,uintptr_t,int,int,int,int,x5_motion_source*,x5_failure*);
int x5_move_timing_v1(void*,void*,uintptr_t,int,float*,float*,int*,x5_failure*);
int x5_entity_event_v1(void*,void*,int,int32_t*,int32_t*,x5_failure*);
void *x5_entity_create(uintptr_t host,uintptr_t sdk,int kind);
int x5_entity_destroy(uintptr_t host,void* holder);
int x5_entity_update(uintptr_t host,void *holder,int operation,int x,int y);
int x5_entity_era_v1(void*,void*,uintptr_t,int32_t*,size_t*,x5_failure*);
void x5_entity_missing(uintptr_t host,char *message);
void x5_host_set_done(uintptr_t,int);
int x5_host_done(uintptr_t host);
#ifdef __cplusplus
}
#endif
