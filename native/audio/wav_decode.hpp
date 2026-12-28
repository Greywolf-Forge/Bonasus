// SPDX-License-Identifier: MIT
#pragma once
#include "wav.hpp"
#include <array>
#include <vector>

namespace x3::audio {



struct WavPcm16 {
    WavInfo info;
    std::uint64_t decoded_frames{};
    std::vector<std::int16_t> samples;
};


struct WavImaTail {
    static constexpr std::size_t max_frames = 7;
    static constexpr std::size_t max_words = max_frames * 2;
    std::array<std::int16_t,max_words> words{};
    std::uint8_t size{};
    bool qualified{};
};





WavPcm16 decode_wav(std::vector<std::uint8_t> bytes,
                   const WavLimits& limits = {}, std::stop_token stop = {});


WavPcm16 decode_resident_wav(std::vector<std::uint8_t> bytes,
                            const WavLimits&, std::stop_token, WavImaTail&);

}
