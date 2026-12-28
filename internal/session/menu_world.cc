//go:build bts319 && linux && amd64 && cgo

#include <tuple>

#include "menu_world.h"
#include "world_bridge.hpp"

using namespace x5world;

extern "C" int x5_menu_ini_axis_v1(void *mod, void *base, int32_t family,
                                   const uint8_t *bytes, size_t count, x5_failure *err) {
    return run(mod, base, err, [&](const Session &s) {
        const char *setter;
        switch (family) {
        case X5_WORLD: setter = "_ZN10CvInitCore12setWorldSizeERK9CvWString"; break;
        case X5_CLIMATE: setter = "_ZN10CvInitCore10setClimateERK9CvWString"; break;
        case X5_SEA: setter = "_ZN10CvInitCore11setSeaLevelERK9CvWString"; break;
        default: throw std::runtime_error("invalid menu world setting");
        }


        std::wstring name;
        if (count) name.assign(bytes, bytes + count);
        auto &ini = s.core("_ZN9CvGlobals14getIniInitCoreEv");
        s.get<void (*)(CvInitCore *, const CvWString &)>(setter)(&ini, CvWString(name));
    });
}

extern "C" int x5_menu_copy_ini_game_v1(void *mod, void *base, int loaded, x5_failure *err) {
    return run(mod, base, err, [&](const Session &s) {
        auto &dest = loaded ? s.core("_ZN9CvGlobals17getLoadedInitCoreEv") : s.core();
        auto &ini = s.core("_ZN9CvGlobals14getIniInitCoreEv");
        s.get<void (*)(CvInitCore *)>("_ZN10CvInitCore12resetPlayersEv")(&dest);
        s.get<void (*)(CvInitCore *, CvInitCore *, bool, bool)>("_ZN10CvInitCore9resetGameEPS_bb")(
            &dest, &ini, true, false);
    });
}




namespace {
struct MapOptionFields : CvInitCore {
    static constexpr int CvInitCore::*hidden = &MapOptionFields::m_iNumHiddenCustomMapOptions;
};
}

extern "C" int x5_menu_restore_ini_map_v1(void *mod, void *base, x5_failure *err) {
    return run(mod, base, err, [&](const Session &s) {
        auto &active = s.core();
        auto &ini = s.core("_ZN9CvGlobals14getIniInitCoreEv");
        auto settings = [&]() {
            return std::make_tuple(active.getWorldSize(), active.getClimate(), active.getSeaLevel(),
                                   active.getEra(), active.getGameSpeed(), active.getNumAdvancedStartPoints(),
                                   active.getMapRandSeed(), active.getSyncRandSeed(), active.getActivePlayer());
        };
        auto before = settings();
        auto name = s.get<CvWString (*)(const CvInitCore *)>("_ZNK10CvInitCore16getMapScriptNameEv");
        auto setName = s.get<void (*)(CvInitCore *, const CvWString &)>("_ZN10CvInitCore16setMapScriptNameERK9CvWString");
        auto setOptions = s.get<void (*)(CvInitCore *, int, const CustomMapOptionTypes *)>(
            "_ZN10CvInitCore19setCustomMapOptionsEiPK20CustomMapOptionTypes");
        int count = ini.getNumCustomMapOptions();
        setName(&active, name(&ini));
        setOptions(&active, count, ini.getCustomMapOptions());
        active.*MapOptionFields::hidden = ini.getNumHiddenCustomMapOptions();
        if (settings() != before)
            throw std::runtime_error("unrelated staging settings changed during map restoration");
        if (name(&active) != name(&ini) || active.getNumCustomMapOptions() != count ||
            active.getNumHiddenCustomMapOptions() != ini.getNumHiddenCustomMapOptions())
            throw std::runtime_error("staging map differs from INI after Back");
        for (int i = 0; i < count; ++i) {
            if (active.getCustomMapOptions()[i] != ini.getCustomMapOptions()[i])
                throw std::runtime_error("staging map option differs from INI after Back");
        }
    });
}

extern "C" int x5_menu_world_values_v1(void *mod, void *base, int32_t *world,
                                       int32_t *climate, int32_t *sea, x5_failure *err) {
    return run(mod, base, err, [&](const Session &s) {
        const auto &active = s.core();
        *world = active.getWorldSize();
        *climate = active.getClimate();
        *sea = active.getSeaLevel();
    });
}
