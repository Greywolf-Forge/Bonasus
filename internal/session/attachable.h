#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    const char *type, *path;
    int id, valid;
} x5_attachable_path;
int x5_named_attachable_path(void*,void*,const char*,x5_attachable_path*,x5_failure*);
int x5_attachable_scale(void*,void*,int,float*,int*,x5_failure*);
#ifdef __cplusplus
}
#endif
