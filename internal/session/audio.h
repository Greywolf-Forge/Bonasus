#pragma once
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
void x5_play_general(uintptr_t,int,char*,int32_t,int32_t,float,float,float);
int x5_audio_disabled(uintptr_t owner);
int32_t x5_audio_tag(uintptr_t owner, char* name, int32_t category);
#ifdef __cplusplus
}
#endif
