//go:build ((x5portable && linux) || windows) && bink && amd64 && cgo

// SPDX-License-Identifier: MIT



#include "media/ffmpeg_dependency.hpp"
#include <stdexcept>
#include <algorithm>
#include <string_view>
#include <utility>
#include <vector>
#ifdef _WIN32
#include "../platform/pe_image.hpp"
#include <filesystem>
#else
#include <dlfcn.h>
#endif
extern "C" {
int x5PortableAVOrigin(const char *, const char *, const char *);
#include <libavcodec/avcodec.h>
#include <libavformat/avformat.h>
#include <libavutil/avutil.h>
#include <libswresample/swresample.h>
#include <libswscale/swscale.h>
}
namespace x3::media {
namespace {
[[noreturn]] void mismatch(const char *why) {
    throw std::runtime_error(std::string("FFmpeg dependency: ") + why);
}
#ifdef _WIN32
#include "av_windows.inc"
#else
void origin(const char *symbol, const char *component, const char *config) {

    auto *address = dlsym(RTLD_DEFAULT, symbol);
    Dl_info info{};
    if (!address || !dladdr(address, &info) || !info.dli_fname)
        mismatch("loaded library origin unavailable");
    if (!x5PortableAVOrigin(component, info.dli_fname, config))
        mismatch("unexpected library path, configuration or SHA-256");
}
#endif
FFmpegDependency check() {
    for (const auto *license :
         {avcodec_license(), avformat_license(), avutil_license(), swscale_license(), swresample_license()})
        if (!license || std::string_view(license) != "LGPL version 2.1 or later")
            mismatch("license profile");
    if (avcodec_version() != LIBAVCODEC_VERSION_INT || avformat_version() != LIBAVFORMAT_VERSION_INT ||
        avutil_version() != LIBAVUTIL_VERSION_INT || swscale_version() != LIBSWSCALE_VERSION_INT ||
        swresample_version() != LIBSWRESAMPLE_VERSION_INT)
        mismatch("loaded versions differ from pinned headers");
    origin("avcodec_version", "avcodec", avcodec_configuration());
    origin("avformat_version", "avformat", avformat_configuration());
    origin("avutil_version", "avutil", avutil_configuration());
    origin("swscale_version", "swscale", swscale_configuration());
    origin("swresample_version", "swresample", swresample_configuration());
    using Decoder = std::pair<std::string, int>;
    std::vector<Decoder> decoders;
    void *iterator = nullptr;
    while (const auto *codec = av_codec_iterate(&iterator)) {
        if (!av_codec_is_decoder(codec) || av_codec_is_encoder(codec) || !codec->name)
            mismatch("encoder or invalid codec");
        decoders.emplace_back(codec->name, static_cast<int>(codec->id));
    }
    auto expected = std::vector<Decoder>{{"binkvideo", AV_CODEC_ID_BINKVIDEO},
                                         {"binkaudio_dct", AV_CODEC_ID_BINKAUDIO_DCT},
                                         {"binkaudio_rdft", AV_CODEC_ID_BINKAUDIO_RDFT}};

    expected.emplace_back("adpcm_ima_wav", AV_CODEC_ID_ADPCM_IMA_WAV);
    expected.emplace_back("adpcm_ms", AV_CODEC_ID_ADPCM_MS);
    expected.emplace_back("pcm_u8", AV_CODEC_ID_PCM_U8);
    expected.emplace_back("pcm_s16le", AV_CODEC_ID_PCM_S16LE);
    std::sort(decoders.begin(), decoders.end());
    std::sort(expected.begin(), expected.end());
    if (decoders != expected)
        mismatch("decoder names/IDs differ from exact configured set");
    std::vector<std::string> demuxers;
    iterator = nullptr;
    while (const auto *demuxer = av_demuxer_iterate(&iterator)) {
        if (!demuxer->name)
            mismatch("invalid demuxer");
        demuxers.emplace_back(demuxer->name);
    }
    std::sort(demuxers.begin(), demuxers.end());
    if (demuxers != std::vector<std::string>{"bink", "wav"})
        mismatch("demuxer names differ from exact configured set");
    iterator = nullptr;
    if (av_muxer_iterate(&iterator))
        mismatch("muxer present");
    for (int output : {0, 1}) {
        iterator = nullptr;
        if (avio_enum_protocols(&iterator, output))
            mismatch("IO protocol present");
    }
    return {
        FFmpegProfile::bink_wav_v1, true,
        "libavformat=" AV_STRINGIFY(
            LIBAVFORMAT_VERSION) " license=LGPL-2.1-or-later shared=5 demuxers=2 decoders=7 protocols=0"};
}
}
FFmpegDependency verify_ffmpeg_dependency() {

    static const auto dependency = check();
    return dependency;
}
}
