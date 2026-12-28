#pragma once
#include <stddef.h>
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
void *x5_room_new(int preset,uint32_t rate,size_t frames,uint64_t now_ms,char *error,size_t length);
void x5_room_delete(void *);
void x5_room_start(void *,float wet,uint64_t now_ms);
int x5_room_begin(void *,size_t frames,uint64_t now_ms);
int x5_room_send(void *,const float *input,size_t frames,float gain,float wet,float scale,uint64_t now_ms);
int x5_room_finish(void *,float *output,size_t frames,int fractional);
#ifdef __cplusplus
}
#endif
