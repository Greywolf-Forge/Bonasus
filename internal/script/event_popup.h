#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {int32_t group; char *text;} x5_edit_value;
typedef struct {int32_t group,value;} x5_spin_value;
typedef struct {int32_t group,value;} x5_pull_value;
int x5_begin_python_form(uintptr_t,char**);
int x5_open_python_form(uintptr_t,char*,int,void*,char**);
int x5_reply_python_form(void*,int32_t,const x5_edit_value*,size_t,const x5_spin_value*,size_t,const x5_pull_value*,size_t,const x5_pull_value*,size_t,const x5_pull_value*,size_t,const x5_pull_value*,size_t,x5_python_failure*);
void x5_release_python_form(void*);
#ifdef __cplusplus
}
#endif
