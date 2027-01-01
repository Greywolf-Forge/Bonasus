//go:build bts319 && and1091 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "and_campaign.h"
#include "world_bridge.hpp"
#include "save_input.hpp"
#include "finders.h"
#include "CvMap.h"
#include "live_save.h"
#include "CvGameAI.h"
#include "CvPlayerAI.h"
#include "CvTeamAI.h"

using namespace x5world;
extern "C" int x5_campaign_identity_v1(void *module, void *base, x5_campaign_identity *out, x5_failure *err) {
    return run(module,base,err,[&](const Session &s){
        auto &active=s.core();
        auto &loaded=s.core("_ZN9CvGlobals17getLoadedInitCoreEv");
        using Number=int(*)(const CvInitCore *);
        using Checksum=unsigned(*)(const CvInitCore *);
#ifdef X5_SDK_RANGE
        out->revision=SAVE_FORMAT_VERSION;
        out->saved_revision=s.get<Number>("x5_read_format")(&loaded);
#else
        out->revision=s.get<Number>("_ZNK10CvInitCore9getSvnRevEv")(&active);
        out->saved_revision=s.get<Number>("_ZNK10CvInitCore17getGameSaveSvnRevEv")(&loaded);
#endif
        out->checksum=s.get<Checksum>("_ZNK10CvInitCore16getAssetCheckSumEv")(&active);
        out->saved_checksum=s.get<Checksum>("_ZNK10CvInitCore24getSavegameAssetCheckSumEv")(&loaded);
    });
}



extern "C" int x5_campaign_read_v1(void *module, void *base, int32_t part, int32_t slot,
                                  uintptr_t owner, x5_failure *err) {
    return run(module,base,err,[&](const Session &s){
        x5save::Input in(owner);
        switch (part) {
        case X5_WRITE_MAP: {
            auto &map=s.get<CvMapExternal &(*)(CvGlobals *)>("_ZN9CvGlobals14getMapExternalEv")(s.gc);
            if (s.core().getType()!=GAME_SP_LOAD || s.get<int (*)(const CvMapExternal *)>("_ZNK13CvMapExternal8numPlotsEv")(&map)!=0)
                throw std::runtime_error("saved map requires an empty SDK map in its active load session");
            auto *utility=s.get<CvDLLUtilityIFaceBase *(*)(CvGlobals *)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
            x5_finders_attach(utility->getFAStarIFace(),module,base);
            s.get<void (*)(CvMapExternal *,FDataStreamBase *)>("_ZN13CvMapExternal4readEP15FDataStreamBase")(&map,&in);
            break;
        }
        case X5_WRITE_TEAM: {
            if (slot < 0 || slot >= s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals12getMAX_TEAMSEv")(s.gc))
                throw std::runtime_error("team outside SDK range");
            auto &team=s.get<CvTeamAI &(*)(TeamTypes)>("_ZN8CvTeamAI13getTeamNonInlE9TeamTypes")(TeamTypes(slot));
            s.get<void (*)(CvTeamAI *,FDataStreamBase *)>("_ZN8CvTeamAI4readEP15FDataStreamBase")(&team,&in);
            break;
        }
        case X5_WRITE_PLAYER: {
            if (slot < 0 || slot >= s.playerCount()) throw std::runtime_error("player outside SDK range");
            auto &player=s.get<CvPlayerAI &(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(slot));
            s.get<void (*)(CvPlayerAI *,FDataStreamBase *)>("_ZN10CvPlayerAI4readEP15FDataStreamBase")(&player,&in);
            break;
        }
        default: throw std::runtime_error("unsupported tagged record");
        }
    });
}

extern "C" int x5_campaign_enable_option_v1(void *module, void *base, int32_t index, x5_failure *err) {
    return run(module,base,err,[&](const Session &s){
        auto &game=s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
        if (index<0 || index>=s.gameOptionCount() ||
            s.get<int (*)(CvGame *)>("_ZN6CvGame11getGameTurnEv")(&game)!=0 ||
            s.get<int (*)(const CvGame *)>("_ZNK6CvGame19getElapsedGameTurnsEv")(&game)!=0)
            throw std::runtime_error("campaign options require a valid option at the start of T0");
        const auto option=GameOptionTypes(index);
        s.get<void (*)(CvGame *,GameOptionTypes,bool)>("_ZN6CvGame9setOptionE15GameOptionTypesb")(&game,option,true);
        if (!s.get<bool (*)(const CvGame *,GameOptionTypes)>("_ZNK6CvGame8isOptionE15GameOptionTypes")(&game,option))
            throw std::runtime_error("campaign option rejected by the active SDK");
    });
}
