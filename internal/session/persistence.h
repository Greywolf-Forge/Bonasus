#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
enum {X5_FILE_QUICK_SAVE,X5_FILE_SAVE,X5_FILE_QUICK_LOAD,X5_FILE_LOAD};
void x5_request_file(uintptr_t,int,int);
int x5_message_time_v1(void*,void*,int32_t*,x5_failure*);
int x5_quick_name(void*,void*,const char**,x5_failure*);
#ifdef __cplusplus
}
#endif
