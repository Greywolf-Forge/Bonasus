//go:build bts319 && linux && amd64 && cgo
// SPDX-License-Identifier: MIT
#include "world_bridge.hpp"
#include "city_effects_sdk.h"
#include "graphics_crt.h"
#include "CvCity.h"
#include "CvInfos.h"




extern "C" int x5_city_effects_at_v1(void* module,void* base,uintptr_t address,
                                    uint32_t mode,uintptr_t token,
                                    x5_city_effect_rows* out,x5_failure* failure) {
    return x5world::run(module,base,failure,[&](const x5world::Session& s) {
        auto* city=reinterpret_cast<CvCity*>(address);
        if(!city || !out || !token)
            throw std::runtime_error("physical City effects lack receiver/output/graphics CRT scope");
        using Names=std::vector<const char*>;
        auto rows=std::make_unique<Names>();
        auto getter=s.get<void(*)(CvCity*,ZoomLevelTypes,Names&)>(
            X5_CITY_EFFECT_GETTER);
        x5_crt_scope lease{};
        lease.getter = reinterpret_cast<uintptr_t>(getter);
        if(!x5_crt_enter(&lease,base,token))
            throw std::runtime_error("physical City graphics CRT scope unavailable or already active");
        try { getter(city,static_cast<ZoomLevelTypes>(mode),*rows); }
        catch(...) { x5_crt_leave(&lease); throw; }
        if(!x5_crt_leave(&lease))
            throw std::runtime_error("incomplete physical City graphics CRT seed/draw");
        *out={rows.get(),rows->data(),rows->size()};
        rows.release();
    });
}
extern "C" int x5_city_effect_type_v1(void* module,void* base,const char* name,
                                    int32_t* out,x5_failure* failure) {
    return x5world::run(module,base,failure,[&](const x5world::Session& s) {
        if(!name || !out) throw std::runtime_error("City effect lookup lacks its name/output");
        *out=s.get<x5info::Find>("_ZNK9CvGlobals20getInfoTypeForStringEPKcb")(s.gc,name,false);
    });
}
extern "C" int x5_city_effect_path_v1(void* module,void* base,int32_t id,
                                    uintptr_t* info,const char** path,x5_failure* failure) {
    return x5world::run(module,base,failure,[&](const x5world::Session& s) {
        if(!info || !path) throw std::runtime_error("City effect path lacks its borrowed outputs");
        auto& selected=s.get<CvEffectInfo&(*)(CvGlobals*,int)>("_ZN9CvGlobals13getEffectInfoEi")(s.gc,id);
        *info=reinterpret_cast<uintptr_t>(&selected);
        *path=s.get<const char*(*)(const CvEffectInfo*)>("_ZNK12CvEffectInfo7getPathEv")(&selected);
    });
}
extern "C" int x5_city_effect_scale_v1(void* module,void* base,uintptr_t address,
                                     float* out,x5_failure* failure) {
    return x5world::run(module,base,failure,[&](const x5world::Session& s) {
        auto* info=reinterpret_cast<const CvEffectInfo*>(address);
        if(!info || !out) throw std::runtime_error("City scale lost its captured EffectInfo");
        *out=s.get<float(*)(const CvScalableInfo*)>("_ZNK14CvScalableInfo8getScaleEv")(
            static_cast<const CvScalableInfo*>(info));
    });
}
