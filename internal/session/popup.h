#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    void *player;
    void *info;
    void *source;
    int32_t owner,kind,script;
    const x5_wide *text;
    size_t size;
} x5_popup_call;
int x5_close_screen_widget_type_v1(void);
int x5_widget_action_v2(void*,void*,int,int,int,int,int,int*,int*,x5_failure*);
int x5_widget_action_v1(void*,void*,int,int,int,int,int*,int*,x5_failure*);
int x5_close_widget_dispatcher_v1(void*,void*,x5_failure*);
int x5_close_popup_dispatcher_v1(void*,void*,x5_failure*);
int x5_take_screen_v1(void*,void*,int,x5_popup_call*,x5_failure*);
int x5_launch_screen_v1(void*,void*,x5_popup_call*,x5_failure*);
int x5_release_screen_v1(void*,void*,x5_popup_call*,x5_failure*);
int x5_popup_processed_v1(void*,void*,x5_popup_call*,int32_t*,int32_t*,x5_failure*);
int x5_receive_popup_processed(void*,void*,int32_t,x5_failure*);
#ifdef __cplusplus
}
#endif
