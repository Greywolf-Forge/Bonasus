#pragma once
#include "bridge.h"
#ifdef __cplusplus
class CvDLLFAStarIFaceBase;
CvDLLFAStarIFaceBase *x5_finders_new(uintptr_t);
void x5_finders_delete(CvDLLFAStarIFaceBase *);
void x5_finders_detach(CvDLLFAStarIFaceBase *);
void x5_finders_globals_ready(CvDLLFAStarIFaceBase *);
void x5_finders_end_world(CvDLLFAStarIFaceBase *);
void x5_finders_attach(CvDLLFAStarIFaceBase *, void *, void *);
extern "C" {
#endif
int x5_go_flood(uintptr_t, void *, int, int, int, int, int, int, int);
enum { X5_PATH_DEST, X5_PATH_ESTIMATE, X5_PATH_EDGE, X5_PATH_PROPAGATE, X5_PATH_LINK, X5_PATH_CLOSE };
enum { X5_LIST_INSERT, X5_LIST_POP, X5_LIST_EDGE };
int x5_go_list_flood(uintptr_t,void *,int,int,int,int,int);
int x5_list_call(void*,int,int,int,int,int,int,int*,x5_failure*);
int x5_go_ordered(uintptr_t, void *, int,int,int,int,int,int,int,int);
void x5_go_path_release(uintptr_t,void *);
int x5_path_call(void *finder,int op,int parent,int node,int change,int known,int heuristic,int *result,x5_failure *);
int x5_flood_step(void *, int, int, int32_t *, int, uint8_t *, x5_failure *);
#ifdef __cplusplus
}
#endif
