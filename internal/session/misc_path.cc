//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "CvArtFileMgr.h"
#include "plot_layers.h"

extern "C" int x5_misc_path_v1(void* module, void* base, const char* tag, const char** path, x5_failure* failure) {
    return x5world::run(module,base,failure,[&](const x5world::Session& s){
        auto &mgr=s.get<CvArtFileMgr &(*)()>("_ZN12CvArtFileMgr11GetInstanceEv")();
        const auto* art=s.get<CvArtInfoMisc*(*)(const CvArtFileMgr*,const char*)>("_ZNK12CvArtFileMgr14getMiscArtInfoEPKc")(&mgr,tag);
        if(!art) throw std::runtime_error(std::string("missing SDK MiscArt ")+tag);
        *path=s.get<const char*(*)(const CvAssetInfoBase*)>("_ZNK15CvAssetInfoBase7getPathEv")(art);
        if(!*path || !**path) throw std::runtime_error(std::string("empty SDK MiscArt path for ")+tag);
    });
}
