//go:build bts319 && linux && amd64 && cgo

#include "saved_game.h"
#include "world_bridge.hpp"
#include "xml_reset.hpp"
#include "save_input.hpp"
#include "CvGameAI.h"
#include "CvRandom.h"
#include <cstring>
#ifdef X5_SDK_SAVE_SCHEMA
#include "save/x5_saved_game.inc"
#endif
using namespace x5world;

extern "C" int x5_saved_game_schema_v1(void *module,void *base,x5_game_schema *out,x5_failure *err) {
    return run(module,base,err,[&](const Session& s) {
        auto count=[&](const char *name) {
            return s.get<int(*)(CvGlobals*)>(name)(s.gc);
        };
        out->players=count("_ZN9CvGlobals14getMAX_PLAYERSEv");
        out->teams=count("_ZN9CvGlobals12getMAX_TEAMSEv");
        out->yields=NUM_YIELD_TYPES;
        out->trade_bytes=sizeof(TradeData);
        out->free_mask=FLTA_INDEX_MASK;
        out->buildings=count("_ZN9CvGlobals19getNumBuildingInfosEv");
        out->units=count("_ZN9CvGlobals15getNumUnitInfosEv");
        out->unit_classes=count("_ZN9CvGlobals20getNumUnitClassInfosEv");
        out->building_classes=count("_ZN9CvGlobals24getNumBuildingClassInfosEv");
        out->projects=count("_ZN9CvGlobals18getNumProjectInfosEv");
        out->civics=count("_ZN9CvGlobals16getNumCivicInfosEv");
        out->votes=count("_ZN9CvGlobals15getNumVoteInfosEv");
        out->religions=count("_ZN9CvGlobals19getNumReligionInfosEv");
        out->corps=count("_ZN9CvGlobals22getNumCorporationInfosEv");
        out->vote_sources=count("_ZN9CvGlobals21getNumVoteSourceInfosEv");
        out->leaders=count("_ZN9CvGlobals21getNumLeaderHeadInfosEv");
        out->traits=count("_ZN9CvGlobals16getNumTraitInfosEv");
        out->civilizations=count("_ZN9CvGlobals23getNumCivilizationInfosEv");
        out->special_units=count("_ZN9CvGlobals22getNumSpecialUnitInfosEv");
        out->special_buildings=count("_ZN9CvGlobals26getNumSpecialBuildingInfosEv");
#ifdef X5_SDK_SAVE_SCHEMA
        out->techs=count("_ZN9CvGlobals15getNumTechInfosEv");
        saved_game_fields(out,s);
#endif
    });
}




extern "C" int x5_check_saved_info_storage_v1(void *module, void *base, const x5_game_schema *l,
        size_t traits, size_t buildings, size_t units, x5_failure *err) {
    return run(module, base, err, [&](const Session& s) {
        auto requireArray = [](const void *info, size_t offset, int columns, const char *name) {
            if (columns == 0) return;
            const void *array = nullptr;
            if (info) std::memcpy(&array, static_cast<const unsigned char*>(info) + offset, sizeof(array));
            if (!array) throw std::runtime_error(std::string("missing native save destination for ") + name);
        };
        auto leader = s.get<CvLeaderHeadInfo&(*)(CvGlobals*,LeaderHeadTypes)>("_ZN9CvGlobals17getLeaderHeadInfoE15LeaderHeadTypes");
        for (int i = 0; i < l->leaders; ++i)
            requireArray(&leader(s.gc, static_cast<LeaderHeadTypes>(i)), traits, l->traits, "leader traits");
        auto civ = s.get<CvCivilizationInfo&(*)(CvGlobals*,CivilizationTypes)>("_ZN9CvGlobals19getCivilizationInfoE17CivilizationTypes");
        for (int i = 0; i < l->civilizations; ++i) {
            const auto &info = civ(s.gc, static_cast<CivilizationTypes>(i));
            requireArray(&info, buildings, l->building_classes, "civilization buildings");
            requireArray(&info, units, l->unit_classes, "civilization units");
        }
    });
}

extern "C" int x5_read_saved_game_v1(void *module,void *base,uintptr_t token,x5_loaded_game *out,x5_failure *err) {
    return run(module,base,err,[&](const Session& sdk) {
        auto& core=sdk.core();
        auto& game=sdk.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(sdk.gc);
        if(core.getType()!=GAME_SP_LOAD || core.getMode()!=GAMEMODE_NORMAL)
            throw std::runtime_error("SDK Game.read needs restored single-player settings");
        x5save::Input input(token);
        x5xml::gameReset([&]{
            sdk.get<void(*)(CvGameAI*,FDataStreamBase*)>("_ZN8CvGameAI4readEP15FDataStreamBase")(&game,&input);
        });
        using Getter=int(*)(const CvGame*);
        out->turn=sdk.get<int(*)(CvGame*)>("_ZN6CvGame11getGameTurnEv")(&game);
        out->elapsed=sdk.get<Getter>("_ZNK6CvGame19getElapsedGameTurnsEv")(&game);
        out->cities=sdk.get<Getter>("_ZNK6CvGame12getNumCitiesEv")(&game);
        out->active=core.getActivePlayer();
        if(out->active!=NO_PLAYER){
            if(out->active<0 || out->active>=sdk.get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(sdk.gc)) throw std::runtime_error("loaded active player outside SDK slots");
            auto id=static_cast<PlayerTypes>(out->active);
            if(!sdk.get<bool(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore8getHumanE11PlayerTypes")(&core,id))
                throw std::runtime_error("local saved perspective does not correspond to a human seat");

            sdk.get<void(*)(CvInitCore*,PlayerTypes,int)>("_ZN10CvInitCore8setNetIDE11PlayerTypesi")(&core,id,0);
        }
        out->replays=sdk.get<Getter>("_ZNK6CvGame20getNumReplayMessagesEv")(&game);
        if(out->replays<=0) throw std::runtime_error("single-player SDK load omitted its replay message");
        out->last_turn=sdk.get<int(*)(const CvGame*,unsigned)>("_ZNK6CvGame20getReplayMessageTurnEj")(&game,out->replays-1);
        const wchar_t *last=sdk.get<const wchar_t*(*)(const CvGame*,unsigned)>("_ZNK6CvGame20getReplayMessageTextEj")(&game,out->replays-1);
        out->last_text=reinterpret_cast<const x5_wide*>(last);
        out->last_text_count=last?std::wcslen(last):0;
        auto seed=sdk.get<decltype(std::declval<CvRandom&>().getSeed())(*)(CvRandom*)>("_ZN8CvRandom7getSeedEv");
        out->map_seed=seed(&sdk.get<CvRandom&(*)(CvGame*)>("_ZN6CvGame10getMapRandEv")(&game));
        out->sync_seed=seed(&sdk.get<CvRandom&(*)(CvGame*)>("_ZN6CvGame12getSorenRandEv")(&game));
    });
}
