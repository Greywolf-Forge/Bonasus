// SPDX-License-Identifier: MIT
#pragma once
#include <cstddef>
#include <cstdint>
#include <optional>
#include <span>
#include <stop_token>
#include <string_view>

namespace x3::audio {
enum class WavEncoding : std::uint8_t { pcm_u8, pcm_s16le, ima_adpcm, ms_adpcm };
std::string_view wav_encoding_name(WavEncoding) noexcept;

struct WavLimits {
    std::size_t max_input_bytes = 16U << 20;
    std::uint64_t max_output_bytes = 16U << 20;
    std::uint64_t max_frames = 4'194'304;
    std::uint32_t max_sample_rate = 192'000;
    std::size_t max_chunks = 256;
    std::size_t max_fmt_bytes = 4096;
    bool allow_legacy_smpl_riff_size = true;
};





struct WavInfo {
    WavEncoding encoding{};
    std::uint16_t channels{}, bits_per_sample{}, block_align{}, samples_per_block{};
    std::uint32_t sample_rate{}, average_bytes_per_second{};
    std::size_t input_bytes{}, data_offset{}, data_bytes{}, chunk_count{};
    std::size_t partial_block_bytes{};
    std::uint64_t blocks{}, capacity_frames{}, logical_frames{};
    std::uint64_t capacity_pcm16_bytes{}, logical_pcm16_bytes{};
    std::optional<std::uint32_t> fact_frames;
    bool legacy_smpl_riff_size{};
};





WavInfo inspect_wav(std::span<const std::uint8_t> bytes,
                    const WavLimits& limits = {}, std::stop_token stop = {});
}
