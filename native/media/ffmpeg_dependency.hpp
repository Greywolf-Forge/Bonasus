// SPDX-License-Identifier: MIT
#pragma once
#include <string>
namespace x3::media {
enum class FFmpegProfile { bink_only_v1, bink_wav_v1 };
struct FFmpegDependency {
    FFmpegProfile profile;
    bool wav;
    std::string description;
};


[[nodiscard]] FFmpegDependency verify_ffmpeg_dependency();
}
