//go:build milesaudio && ((pulse && linux) || (windows && bink)) && amd64 && cgo

#include "decoder.h"
#define DR_MP3_IMPLEMENTATION
#define DR_MP3_NO_STDIO
#define DRMP3_API static
#include "dr_mp3.h"
#include <new>

static size_t read_audio(void *t, void *target, size_t size) {
  return x5_source_read((uintptr_t)t, target, size);
}
static drmp3_bool32 seek_audio(void *t, int offset, drmp3_seek_origin origin) {
  int whence;
  switch (origin) {
  case DRMP3_SEEK_SET:
    whence = 0;
    break;
  case DRMP3_SEEK_CUR:
    whence = 1;
    break;
  case DRMP3_SEEK_END:
    whence = 2;
    break;
  default:
    return DRMP3_FALSE;
  }
  return x5_source_seek((uintptr_t)t, offset, whence) >= 0;
}
static drmp3_bool32 tell_audio(void *t, drmp3_int64 *position) {
  auto where = x5_source_seek((uintptr_t)t, 0, 1);
  if (where < 0)
    return DRMP3_FALSE;
  *position = where;
  return DRMP3_TRUE;
}
void *x5_mp3_open(uintptr_t token, uint32_t *rate, uint32_t *channels) {
  auto *d = new (std::nothrow) drmp3;
  if (!d)
    return nullptr;
  if (!drmp3_init(d, read_audio, seek_audio, tell_audio, nullptr, (void *)token,
                  nullptr)) {
    delete d;
    return nullptr;
  }
  *rate = d->sampleRate;
  *channels = d->channels;
  return d;
}
void x5_mp3_close(void *d) {
  drmp3_uninit((drmp3 *)d);
  delete (drmp3 *)d;
}
size_t x5_mp3_read(void *d, size_t frames, int16_t *target) {
  return drmp3_read_pcm_frames_s16((drmp3 *)d, frames, target);
}
int x5_mp3_rewind(void *d) { return drmp3_seek_to_pcm_frame((drmp3 *)d, 0); }
