#pragma once
#include <stddef.h>
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct { uintptr_t session; uint64_t generation,serial; } x5_script_sign_ref;
typedef struct { int32_t x,y,player; uint16_t* caption; size_t units; } x5_script_sign_value;
int x5_script_sign_send(uintptr_t,int,int32_t,int32_t,int32_t,char*,size_t,char**);
int x5_script_sign_count(uintptr_t,int32_t*,char**);
int x5_script_sign_at(uintptr_t,int32_t,x5_script_sign_ref*,char**);
int x5_script_sign_read(uintptr_t,x5_script_sign_ref,x5_script_sign_value*,char**);
#ifdef __cplusplus
}
#endif
