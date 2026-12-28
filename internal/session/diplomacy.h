#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
enum { X5_DIPLO_IS_OPEN, X5_DIPLO_PARTNER, X5_DIPLO_REQUEST_CLOSE };
int x5_diplomacy_screen(uintptr_t,int);
void x5_diplomacy_attitude_v1(uintptr_t,int);
void x5_diplomacy_begin(uintptr_t,void*,int);

int x5_end_mp_diplomacy(uintptr_t);
int x5_mp_diplomacy_present_v1(void*,void*,int*,x5_failure*);
typedef struct { int alive,human; void *player; } x5_diplo_player;
int x5_diplo_player_v1(void*,void*,int,x5_diplo_player*,x5_failure*);
int x5_diplomacy_enqueue_v1(void*,void*,void*,void*,x5_failure*);
#ifdef __cplusplus
}
#endif
