// SPDX-License-Identifier: MIT
#pragma once

#include "wav_decode.hpp"

namespace x3::audio {


inline std::optional<std::uint8_t> resident_ima_tail_words(const WavInfo& info) noexcept {
    if (info.encoding != WavEncoding::ima_adpcm || info.bits_per_sample != 4 ||
        !info.fact_frames || !*info.fact_frames || *info.fact_frames != info.logical_frames ||
        info.capacity_frames < info.logical_frames)
        return std::nullopt;

    const bool mono = info.channels == 1 && (
        (info.sample_rate == 22050 && info.block_align == 512 && info.samples_per_block == 1017) ||
        (info.sample_rate == 44100 && info.block_align == 1024 && info.samples_per_block == 2041) ||
        (info.sample_rate == 9200 && info.block_align == 256 && info.samples_per_block == 505));
    const bool stereo = info.channels == 2 && (
        ((info.sample_rate == 22050 || info.sample_rate == 28500) &&
         info.block_align == 1024 && info.samples_per_block == 1017) ||
        (info.sample_rate == 44100 && info.block_align == 2048 && info.samples_per_block == 2041));
    const auto extra_frames = info.capacity_frames - info.logical_frames;
    if ((!mono && !stereo) || extra_frames > WavImaTail::max_frames) return std::nullopt;
    return static_cast<std::uint8_t>(extra_frames * info.channels);
}
}
