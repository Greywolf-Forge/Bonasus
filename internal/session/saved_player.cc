//go:build bts319 && linux && amd64 && cgo

#include "saved_player.h"
#include "world_bridge.hpp"
#include "save_input.hpp"
#include "CvPlayerAI.h"
#ifdef X5_SDK_SAVE_SCHEMA
#include "save/x5_saved_player.inc"
#endif
using namespace x5world;

namespace {
int playerSlots(const Session &s) {
 return s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
}




void restoreLocalName(const Session &s, PlayerTypes id, const CvPlayer &player) {
    auto &core = s.core();
    if (id != core.getActivePlayer()) return;
    auto key = s.get<const CvWString &(*)(const CvInitCore *, PlayerTypes)>(
        "_ZNK10CvInitCore16getLeaderNameKeyE11PlayerTypes");
    if (!key(&core, id).empty()) return;

    const auto type = s.get<LeaderHeadTypes (*)(const CvPlayer *)>(
        "_ZNK8CvPlayer13getLeaderTypeEv")(&player);
    const auto &leaders = s.infos<CvLeaderHeadInfo>("_ZN9CvGlobals17getLeaderHeadInfoEv");
    if (type < 0 || size_t(type) >= leaders.size() || !leaders[type])
        throw std::runtime_error("saved local leader outside active SDK table");

    const auto *name = s.get<const wchar_t *(*)(const CvPlayer *, unsigned)>(
        "_ZNK8CvPlayer7getNameEj")(&player, 0);
    if (!name || !*name)
        throw std::runtime_error("active SDK returned an empty local leader name");

    const CvWString resolved(name);
    s.get<void (*)(CvInitCore *, PlayerTypes, const CvWString &)>(
        "_ZN10CvInitCore13setLeaderNameE11PlayerTypesRK9CvWString")(&core, id, resolved);
}
}
int x5_assigned_network_id(void *module,void *base,int slot){
    Session s(module,base);
    if(slot<0 || slot>=playerSlots(s) || s.core().getType()!=GAME_SP_LOAD)
        throw std::runtime_error("network assignment outside active single-player load");
    return s.get<int(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore8getNetIDE11PlayerTypes")(&s.core(),static_cast<PlayerTypes>(slot));
}
extern "C" int x5_saved_player_schema_v1(void *module,void *base,x5_player_schema *out,x5_failure *e){
    return run(module,base,e,[&](const Session&s){
        auto count=[&](const char *name){auto n=s.get<int(*)(CvGlobals*)>(name)(s.gc); if(n<0) throw std::runtime_error("negative SDK Info count"); return n;};
        out->players=playerSlots(s);
        out->teams=count("_ZN9CvGlobals12getMAX_TEAMSEv");
        if(out->players<=0 || out->teams<=0)throw std::runtime_error("active provider has no player/team slots");
        out->yields=count("_ZNK9CvGlobals18getNUM_YIELD_TYPESEv");
        out->commerce=count("_ZNK9CvGlobals21getNUM_COMMERCE_TYPESEv");
        out->domains=NUM_DOMAIN_TYPES;
        out->feats=NUM_FEAT_TYPES;
        out->options=NUM_PLAYEROPTION_TYPES;
        out->cityplots=count("_ZN9CvGlobals17getNUM_CITY_PLOTSEv");
        out->unitais=NUM_UNITAI_TYPES;
        out->contacts=NUM_CONTACT_TYPES;
        out->memories=NUM_MEMORY_TYPES;
        out->freeindexmask=FLTA_INDEX_MASK;
        out->xybytes=sizeof(XYCoords);
        out->idbytes=sizeof(IDInfo);
        out->missionbytes=sizeof(MissionData);
        out->tradebytes=sizeof(TradeData);
        out->orderbytes=sizeof(OrderData);
        out->bonuses=count("_ZN9CvGlobals16getNumBonusInfosEv");
        out->improvements=count("_ZN9CvGlobals22getNumImprovementInfosEv");
        out->buildings=count("_ZN9CvGlobals19getNumBuildingInfosEv");
        out->features=count("_ZN9CvGlobals18getNumFeatureInfosEv");
        out->unitclasses=count("_ZN9CvGlobals20getNumUnitClassInfosEv");
        out->buildingclasses=count("_ZN9CvGlobals24getNumBuildingClassInfosEv");
        out->hurries=count("_ZN9CvGlobals16getNumHurryInfosEv");
        out->specialbuildings=count("_ZN9CvGlobals26getNumSpecialBuildingInfosEv");
        out->civicoptions=count("_ZN9CvGlobals22getNumCivicOptionInfosEv");
        out->religions=count("_ZN9CvGlobals19getNumReligionInfosEv");
        out->corps=count("_ZN9CvGlobals22getNumCorporationInfosEv");
        out->upkeeps=count("_ZN9CvGlobals17getNumUpkeepInfosEv");
        out->specialists=count("_ZN9CvGlobals21getNumSpecialistInfosEv");
        out->techs=count("_ZN9CvGlobals15getNumTechInfosEv");
        out->votesources=count("_ZN9CvGlobals21getNumVoteSourceInfosEv");
        out->projects=count("_ZN9CvGlobals18getNumProjectInfosEv");
        out->units=count("_ZN9CvGlobals15getNumUnitInfosEv");
        out->unitcombats=count("_ZN9CvGlobals21getNumUnitCombatInfosEv");
        out->promotions=count("_ZN9CvGlobals20getNumPromotionInfosEv");
        out->terrains=count("_ZN9CvGlobals18getNumTerrainInfosEv");
        out->emphasizes=count("_ZN9CvGlobals20getNumEmphasizeInfosEv");
        out->eventtriggers=count("_ZN9CvGlobals23getNumEventTriggerInfosEv");
        out->traderoutes=s.get<int(*)(const CvGlobals*,const char*)>("_ZNK9CvGlobals12getDefineINTEPKc")(s.gc,"MAX_TRADE_ROUTES");
#ifdef X5_SDK_SAVE_SCHEMA
        saved_player_fields(out,s);
#endif
    });
}


extern "C" int x5_saved_consumption_rows_v1(void *module,void *base,int32_t *rows,int32_t buildings,x5_failure *e){
    return run(module,base,e,[&](const Session&s){
        const auto& catalog=s.infos<CvBuildingInfo>("_ZN9CvGlobals15getBuildingInfoEv");
        if(!rows || buildings<=0 || catalog.size()!=size_t(buildings))
            throw std::runtime_error("invalid SDK building row count");
        auto consumed=s.get<int(*)(const CvBuildingInfo*)>("_ZNK14CvBuildingInfo21getNumConsumedBonusesEv");
        for(int i=0;i<buildings;++i){
            if(!catalog[i] || (rows[i]=consumed(catalog[i]))<0)
                throw std::runtime_error("invalid SDK building consumption count");
        }
    });
}
extern "C" int x5_read_saved_player_v1(void *module,void *base,int32_t slot,uintptr_t token,x5_loaded_player *out,x5_failure *e){
    return run(module,base,e,[&](const Session&s){
        if(slot<0 || slot>=playerSlots(s))throw std::runtime_error("invalid SDK saved player slot");
        auto id=static_cast<PlayerTypes>(slot);
        auto& player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(id);
        x5save::Input in(token);
        s.get<void(*)(CvPlayerAI*,FDataStreamBase*)>("_ZN10CvPlayerAI4readEP15FDataStreamBase")(&player,&in);
        out->id=s.get<PlayerTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer5getIDEv")(&player);
        if(out->id!=slot)throw std::runtime_error("SDK saved player identity mismatch");
        out->alive=s.get<bool(*)(const CvPlayer*)>("_ZNK8CvPlayer7isAliveEv")(&player);
        out->human=s.get<bool(*)(const CvPlayer*)>("_ZNK8CvPlayer7isHumanEv")(&player);
        out->team=s.get<TeamTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer7getTeamEv")(&player);
        auto val=[&](const char *name){return s.get<int(*)(const CvPlayer*)>(name)(&player);};
        out->cities=val("_ZNK8CvPlayer12getNumCitiesEv");out->units=val("_ZNK8CvPlayer11getNumUnitsEv");
        out->gold=val("_ZNK8CvPlayer7getGoldEv");out->population=val("_ZNK8CvPlayer18getTotalPopulationEv");
        out->network=val("_ZNK8CvPlayer8getNetIDEv");
        restoreLocalName(s, id, player);
    });
}
