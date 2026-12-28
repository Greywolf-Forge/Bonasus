//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "world_bridge.hpp"
#include "unit_portrait_source.h"
#include "CvGameAI.h"
#include "CvInfos.h"
#include "CvPlayerAI.h"

namespace {
const CvArtInfoUnit *unitPortraitArt(void *raw) {
    if (!raw) throw std::runtime_error("UnitPortrait selected a NULL CvArtInfoUnit");
    return static_cast<const CvArtInfoUnit *>(raw);
}
}

extern "C" int x5_unit_portrait_source_v1(void *mod, void *base, int32_t unit,
    x5_unit_portrait_source *out, x5_failure *error) {
    return x5world::run(mod, base, error, [&](const x5world::Session &s) {
        auto game = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv");
        out->active = s.get<PlayerTypes (*)(const CvGame *)>(
            "_ZNK6CvGame15getActivePlayerEv")(&game(s.gc));
        out->art_player = out->active;
        if (out->active == -1)
            out->art_player = s.get<int (*)(const CvGlobals *)>(
                "_ZNK9CvGlobals16getMaxCivPlayersEv")(s.gc);


        out->domain = s.get<DomainTypes (*)(const CvGame *, UnitTypes)>(
            "_ZNK6CvGame13getUnitDomainE9UnitTypes")(&game(s.gc), UnitTypes(unit));
        auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
            "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(out->art_player));
        const auto *art = s.get<const CvArtInfoUnit *(*)(const CvPlayer *, UnitTypes, int)>(
            "_ZNK8CvPlayer14getUnitArtInfoE9UnitTypesi")(&player, UnitTypes(unit), 0);
        out->art = const_cast<CvArtInfoUnit *>(art);
    });
}

extern "C" int x5_unit_portrait_string_v1(void *mod, void *base, void *raw,
    int operation, const char **out, x5_failure *error) {
    return x5world::run(mod, base, error, [&](const x5world::Session &s) {
        const auto *art = unitPortraitArt(raw);
        switch (operation) {
        case X5_UNIT_SOURCE_KFM:
            *out = s.get<const char *(*)(const CvArtInfoAsset *)>("_ZNK14CvArtInfoAsset6getKFMEv")(art); break;
        case X5_UNIT_SOURCE_SHADER_NIF:
            *out = s.get<const char *(*)(const CvArtInfoUnit *)>("_ZNK13CvArtInfoUnit12getShaderNIFEv")(art); break;
        case X5_UNIT_SOURCE_NIF:
            *out = s.get<const char *(*)(const CvArtInfoAsset *)>("_ZNK14CvArtInfoAsset6getNIFEv")(art); break;
        case X5_UNIT_SOURCE_SHADOW_NIF:
            *out = s.get<const char *(*)(const CvArtInfoUnit *)>("_ZNK13CvArtInfoUnit12getShadowNIFEv")(art); break;
        default: throw std::runtime_error("unknown UnitPortrait string receiver");
        }
    });
}

extern "C" int x5_unit_portrait_scalar_v1(void *mod, void *base, void *raw,
    int operation, float *out, x5_failure *error) {
    return x5world::run(mod, base, error, [&](const x5world::Session &s) {
        const auto *art = unitPortraitArt(raw);
        switch (operation) {
        case X5_UNIT_SOURCE_SCALE:
            *out = s.get<float (*)(const CvScalableInfo *)>("_ZNK14CvScalableInfo8getScaleEv")(art); break;
        case X5_UNIT_SOURCE_INTERFACE_SCALE:
            *out = s.get<float (*)(const CvScalableInfo *)>("_ZNK14CvScalableInfo17getInterfaceScaleEv")(art); break;
        case X5_UNIT_SOURCE_SHADOW_SCALE:
            *out = s.get<float (*)(const CvArtInfoUnit *)>("_ZNK13CvArtInfoUnit14getShadowScaleEv")(art); break;
        default: throw std::runtime_error("unknown UnitPortrait scalar receiver");
        }
    });
}

extern "C" int x5_unit_portrait_flag_v1(void *mod, void *base, void *raw,
    int operation, int *out, x5_failure *error) {
    return x5world::run(mod, base, error, [&](const x5world::Session &s) {
        const auto *art = unitPortraitArt(raw);
        switch (operation) {
        case X5_UNIT_SOURCE_ACT_AS_LAND:
            *out = s.get<bool (*)(const CvArtInfoUnit *)>("_ZNK13CvArtInfoUnit12getActAsLandEv")(art); break;
        case X5_UNIT_SOURCE_ACT_AS_AIR:
            *out = s.get<bool (*)(const CvArtInfoUnit *)>("_ZNK13CvArtInfoUnit11getActAsAirEv")(art); break;
        default: throw std::runtime_error("unknown UnitPortrait flag receiver");
        }
    });
}
