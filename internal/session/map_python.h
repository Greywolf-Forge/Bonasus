#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
class CvDLLPythonIFaceBase;
CvDLLPythonIFaceBase *x5_python_interface_new(uintptr_t services,void *provider,void *base);
void x5_python_interface_free(CvDLLPythonIFaceBase*);
extern "C" {
#endif
int x5_module_exists(uintptr_t,char*,int);
int x5_map_exists(uintptr_t owner, char *name);
int x5_map_description(char *name);
int x5_map_default(uintptr_t owner);
enum { X5_PY_ABSENT, X5_PY_KEEP_RESULT, X5_PY_WRITE_RESULT };
enum { X5_RESULT_VOID, X5_RESULT_VECTOR, X5_RESULT_WIDE, X5_RESULT_NARROW, X5_RESULT_BYTES, X5_RESULT_FLOATS };
int x5_map_other(uintptr_t,char*,char*,void*,int,int32_t**,size_t*);
int x5_map_live(uintptr_t owner);
char *x5_selected_map(uintptr_t owner,x5_wide *name,size_t size);
int x5_map_scalar(uintptr_t owner, char *module, char *method, void *args, int32_t *out);
void x5_python_refused(uintptr_t owner,char *method);
typedef struct { int32_t count,hidden; int32_t *values; } x5_map_settings;
int x5_select_map_v1(void *module,void *base,const x5_wide *name,size_t size,x5_map_settings *out,x5_failure *failure);
#ifdef __cplusplus
}
#endif
