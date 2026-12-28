//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "world_bridge.hpp"
#include "misc_scale.h"
#include "CvArtFileMgr.h"



extern "C" int x5_misc_scale_v1(void* module, void* base, const char* tag,
                               float* value, x5_failure* failure) {
    return x5world::run(module, base, failure, [&](const x5world::Session& s) {
        if (!tag || !value) throw std::runtime_error("MiscArt scale lacks tag/output");
        auto& manager = s.get<CvArtFileMgr&(*)()>("_ZN12CvArtFileMgr11GetInstanceEv")();
        const auto* art = s.get<CvArtInfoMisc*(*)(const CvArtFileMgr*,const char*)>(
            "_ZNK12CvArtFileMgr14getMiscArtInfoEPKc")(&manager, tag);
        if (!art) throw std::runtime_error(std::string("missing SDK MiscArt ") + tag);
        *value = s.get<float(*)(const CvScalableInfo*)>(
            "_ZNK14CvScalableInfo8getScaleEv")(art);
    });
}
