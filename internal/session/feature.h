#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
enum { X5_FEATURE_RESET=1, X5_FEATURE_VISIBILITY, X5_FEATURE_ADD, X5_FEATURE_TEXTURE };
void x5_feature_command(uintptr_t,void*,int,char*,char*,int);
typedef struct {
    void *holder;
    const char *path;
    int variety,quarter,animated,light;
    float scale;
} x5_feature_art;
int x5_feature_source(void*,void*,int,int,int,x5_feature_art*,x5_failure*);
char *x5_pick_feature_tag(uintptr_t,void*,int,int);
int x5_feature_tag(void*,void*,int,int,int,const char*,char**,x5_failure*);
#ifdef __cplusplus
}
#endif
