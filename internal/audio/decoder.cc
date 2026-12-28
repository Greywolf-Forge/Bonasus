//go:build milesaudio && ((pulse && linux) || (windows && bink)) && amd64 && cgo

#include "decoder.h"
#include "audio/wav_decode.hpp"
#include <cstdio>
#include <memory>
#include <limits>
#include <stdexcept>

int x5_audio_decode(const unsigned char *bytes, size_t size, x5_pcm *out,
                    char *error, size_t length) {
  try {
    if (!size)
      throw std::runtime_error("empty encoded audio");
    std::vector<uint8_t> source(bytes, bytes + size);


    x3::audio::WavLimits limits;
    limits.max_input_bytes = size;
    limits.max_chunks = size / 8 + 1;
    limits.max_fmt_bytes = size;
    limits.max_frames = std::numeric_limits<uint64_t>::max();
    limits.max_output_bytes = std::numeric_limits<size_t>::max();
    limits.max_sample_rate = std::numeric_limits<uint32_t>::max();
    auto pcm = x3::audio::decode_wav(std::move(source), limits);
    if (pcm.samples.empty())
      throw std::runtime_error("empty decoded WAV");

    auto owner = std::make_unique<x3::audio::WavPcm16>(std::move(pcm));
    *out = {owner.get(), owner->samples.data(), owner->samples.size(),
            owner->info.sample_rate, owner->info.channels};
    owner.release();
    return 1;
  } catch (const std::exception &e) {
    std::snprintf(error, length, "%s", e.what());
  } catch (...) {
    std::snprintf(error, length, "unknown audio decode error");
  }
  return 0;
}

void x5_audio_release(void *owner) {
  delete static_cast<x3::audio::WavPcm16 *>(owner);
}
