//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "diplomacy.h"
#include "CvDiploParameters.h"
#include "CvPlayerAI.h"

extern "C" int x5_diplo_player_v1(void *mod, void *base, int recipient,
                                  x5_diplo_player *v, x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &s) {
        const int count = s.get<int (*)(CvGlobals *)>(
            "_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
        if (recipient < 0 || recipient >= count)
            throw std::runtime_error("invalid diplomacy recipient");
        auto &p = s.get<CvPlayerAI &(*)(PlayerTypes)>(
            "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(
            static_cast<PlayerTypes>(recipient));
        v->alive =
            s.get<bool (*)(const CvPlayer *)>("_ZNK8CvPlayer7isAliveEv")(&p);
        v->human =
            s.get<bool (*)(const CvPlayer *)>("_ZNK8CvPlayer7isHumanEv")(&p);
        v->player = &p;
    });
}
extern "C" int x5_diplomacy_enqueue_v1(void *mod, void *base, void *player,
                                       void *source, x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &s) {
        s.get<void (*)(CvPlayer *, CvDiploParameters *)>(
            "_ZN8CvPlayer12addDiplomacyEP17CvDiploParameters")(
            static_cast<CvPlayer *>(player),
            static_cast<CvDiploParameters *>(source));
    });
}

extern "C" int x5_mp_diplomacy_present_v1(void *mod, void *base, int *present,
                                          x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &s) {
        *present = s.get<CMPDiplomacyScreen *(*)(CvGlobals *)>(
            "_ZN9CvGlobals20getMPDiplomacyScreenEv")(s.gc) != nullptr;
    });
}
