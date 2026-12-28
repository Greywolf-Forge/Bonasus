#pragma once
#include "bridge.h"
#ifdef __cplusplus
class CvMessageData;
void x5_sp_send(uintptr_t, void *, void *, CvMessageData *);
extern "C" {
#endif
enum { X5_FOCUS, X5_CITY_SCREEN, X5_COMBAT_GET, X5_COMBAT_SET, X5_WIDGET_FOCUS };
int x5_sp_game_active(uintptr_t);
int x5_host_game_initializing(uintptr_t);
int x5_sp_input_focus(uintptr_t, int, int);
int x5_go_keep_message_v2(uintptr_t, void *, int);
int x5_sp_execute(void *, void *, int, x5_failure *);
int x5_receive_diplomacy_processed_v1(void *, void *, int32_t, x5_failure *);
int x5_sp_complete(void *, void *, x5_failure *);
#ifdef __cplusplus
}
#endif
