//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "CvRandom.h"
#include "setup_random.h"

extern "C" int x5_setup_draw_v1(void *module, void *base, uint32_t *seed, uint16_t bound,
                                 const char *label, uint16_t *out, size_t count, x5_failure *err) {
    return x5world::run(module, base, err, [&](const x5world::Session &s) {
        auto construct = s.get<void (*)(CvRandom *)>("_ZN8CvRandomC1Ev");
        auto destroy = s.get<void (*)(CvRandom *)>("_ZN8CvRandomD1Ev");
        using Seed = decltype(std::declval<CvRandom &>().getSeed());
        static_assert(std::is_same_v<Seed, unsigned long> || std::is_same_v<Seed, unsigned int>);
        auto init = s.get<void (*)(CvRandom *, Seed)>(
            std::is_same_v<Seed, unsigned long> ? "_ZN8CvRandom4initEm" : "_ZN8CvRandom4initEj");
        auto draw = s.get<unsigned short (*)(CvRandom *, unsigned short, const char *)>("_ZN8CvRandom3getEtPKc");
        auto current = s.get<Seed (*)(CvRandom *)>("_ZN8CvRandom7getSeedEv");
        alignas(CvRandom) unsigned char storage[sizeof(CvRandom)];
        auto *object = reinterpret_cast<CvRandom *>(storage);
        construct(object);
        std::unique_ptr<CvRandom, decltype(destroy)> lifetime(object, destroy);
        init(object, *seed);
        for (size_t i = 0; i < count; ++i) out[i] = draw(object, bound, label);
        *seed = current(object);
    });
}

extern "C" int x5_world_players_v1(void *module, void *base, int32_t ordinal, int32_t *players, x5_failure *err) {
    return x5world::run(module, base, err, [&](const x5world::Session &s) {
        auto *world = s.infos<CvWorldInfo>("_ZN9CvGlobals12getWorldInfoEv").at(ordinal);
        *players = s.get<int (*)(const CvWorldInfo *)>("_ZNK11CvWorldInfo17getDefaultPlayersEv")(world);
    });
}

extern "C" int x5_map_option_v1(void *module, void *base, int32_t index, int32_t value, x5_failure *err) {
    return x5world::run(module,base,err,[&](const x5world::Session &s){
        auto &core=s.core();
        if(index<0 || index>=core.getNumCustomMapOptions())throw std::runtime_error("map option outside native InitCore");
        s.get<void(*)(CvInitCore*,int,CustomMapOptionTypes)>("_ZN10CvInitCore18setCustomMapOptionEi20CustomMapOptionTypes")(&core,index,static_cast<CustomMapOptionTypes>(value));
        auto actual=s.get<CustomMapOptionTypes(*)(const CvInitCore*,int)>("_ZNK10CvInitCore18getCustomMapOptionEi")(&core,index);
        if(actual!=value)throw std::runtime_error("map option native readback differs");
    });
}
