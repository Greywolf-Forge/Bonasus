#pragma once
#include <stdint.h>
#include <stddef.h>
typedef struct {
  void *owner;
  const int16_t *data;
  size_t words;
  uint32_t rate, channels;
} x5_pcm;
#ifdef __cplusplus
extern "C" {
#endif
void *x5_mp3_open(uintptr_t, uint32_t *, uint32_t *);
void x5_mp3_close(void *);
size_t x5_mp3_read(void *, size_t, int16_t *);
int x5_mp3_rewind(void *);
size_t x5_source_read(uintptr_t, void *, size_t);
int64_t x5_source_seek(uintptr_t, int64_t, int);
void x5_audio_release(void *);
int x5_audio_decode(const unsigned char *, size_t, x5_pcm *, char *, size_t);
#ifdef __cplusplus
}
#endif
