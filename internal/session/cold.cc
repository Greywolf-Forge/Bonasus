//go:build bts319 && linux && amd64 && cgo

#include "cold.h"
#include "world_bridge.hpp"

extern "C" int x5_apply_saved_init_v1(void *module, void *base, x5_cold_init *out, x5_failure *error) {
    return x5world::run(module,base,error,[&](const x5world::Session& sdk) {
        auto& active=sdk.core();
        auto& loaded=sdk.core("_ZN9CvGlobals17getLoadedInitCoreEv");
        if(active.getMode()!=GAMEMODE_NORMAL || active.getType()!=GAME_NONE || loaded.getMode()!=GAMEMODE_NORMAL)
            throw std::runtime_error("cold initialization requires a freshly prepared normal session");
        auto wb=sdk.get<bool(*)(const CvInitCore*)>("_ZNK10CvInitCore14getWBMapScriptEv");
        const bool authored=wb(&loaded);
        if(loaded.getType()!=GAME_SP_NEW && loaded.getType()!=GAME_SP_LOAD &&
           !(authored && loaded.getType()==GAME_SP_SCENARIO))
            throw std::runtime_error("saved session is outside the single-player load path");
        auto civ=sdk.get<CivilizationTypes(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore6getCivE11PlayerTypes");
        auto team=sdk.get<TeamTypes(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore7getTeamE11PlayerTypes");
        auto playable=sdk.get<bool(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore14getPlayableCivE11PlayerTypes");
        auto human=sdk.get<bool(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore8getHumanE11PlayerTypes");
        auto color=sdk.get<PlayerColorTypes(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore8getColorE11PlayerTypes");
        const auto &colors=sdk.infos<CvPlayerColorInfo>("_ZN9CvGlobals18getPlayerColorInfoEv");
        auto status=sdk.get<SlotStatus(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore13getSlotStatusE11PlayerTypes");
        auto claim=sdk.get<SlotClaim(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore12getSlotClaimE11PlayerTypes");
        auto type=sdk.get<void(*)(CvInitCore*,GameType)>("_ZN10CvInitCore7setTypeE8GameType");
        auto game=sdk.get<void(*)(CvInitCore*,CvInitCore*,bool,bool)>("_ZN10CvInitCore9resetGameEPS_bb");
        auto players=sdk.get<void(*)(CvInitCore*,CvInitCore*,bool,bool)>("_ZN10CvInitCore12resetPlayersEPS_bb");
        const auto &civs=sdk.infos<CvCivilizationInfo>("_ZN9CvGlobals19getCivilizationInfoEv");
        out->players=sdk.get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(sdk.gc);
        const int teams=sdk.get<int(*)(CvGlobals*)>("_ZN9CvGlobals12getMAX_TEAMSEv")(sdk.gc);


        for(int i=0;i<out->players;++i) {
            auto id=static_cast<PlayerTypes>(i);
            auto c=civ(&loaded,id);
            auto t=team(&loaded,id);
            auto slot=status(&loaded,id);
            auto palette=color(&loaded,id);
            if ((slot==SS_TAKEN || slot==SS_COMPUTER) && c!=NO_CIVILIZATION &&
                (palette < 0 || size_t(palette)>=colors.size() || !colors[palette]))
                throw std::runtime_error("invalid saved color for player "+std::to_string(i));
            if(c!=NO_CIVILIZATION && (c<0 || size_t(c)>=civs.size() || !civs[c]))
                throw std::runtime_error("saved civilization ordinal outside active SDK family");
            if(t!=NO_TEAM && (t<0 || t>=teams))
                throw std::runtime_error("saved team ordinal outside active SDK");
        }
        type(&active,GAME_SP_LOAD);
        game(&active,&loaded,false,true);
#ifdef X5_SDK_RANGE


        sdk.get<void(*)(CvInitCore*)>("_ZN10CvInitCore12endGameSetupEv")(&active);



        auto reserve=sdk.get<void(*)(CvInitCore*,PlayerTypes,SlotClaim)>(
            "_ZN10CvInitCore12setSlotClaimE11PlayerTypes9SlotClaim");
        for(int i=0;i<out->players;++i) {
            auto id=static_cast<PlayerTypes>(i);
            if(status(&loaded,id)==SS_TAKEN)
                reserve(&active,id,claim(&loaded,id));
        }
#endif
        players(&active,&loaded,false,false);
        if(active.getType()!=GAME_SP_LOAD || active.getGameTurn()!=loaded.getGameTurn())
            throw std::runtime_error("native cold session did not preserve the load type or saved turn");
        if(wb(&active)!=authored || (authored && (active.getWBMapNoPlayers()!=loaded.getWBMapNoPlayers() ||
           active.getNumCustomMapOptions()!=loaded.getNumCustomMapOptions() ||
           active.getNumHiddenCustomMapOptions()!=loaded.getNumHiddenCustomMapOptions())))
            throw std::runtime_error("native cold session changed saved WorldBuilder options");
        out->turn=active.getGameTurn(); out->active=active.getActivePlayer();
        out->advanced_points=active.getNumAdvancedStartPoints();
        if(out->advanced_points!=loaded.getNumAdvancedStartPoints())throw std::runtime_error("active Advanced Start points differ from saved InitCore");
        out->victories=active.getNumVictories(); out->options=active.getNumCustomMapOptions();
        for(int i=0;i<out->players;++i) {
            const auto id=static_cast<PlayerTypes>(i);
            auto slot=status(&active,id);
            if(color(&active,id)!=color(&loaded,id) || civ(&active,id)!=civ(&loaded,id) || team(&active,id)!=team(&loaded,id) ||
               slot!=status(&loaded,id) || claim(&active,id)!=claim(&loaded,id) ||
               playable(&active,id)!=playable(&loaded,id))
                throw std::runtime_error("load disagrees with saved slot getters at slot "+std::to_string(i));
            out->humans+=human(&active,id);
            out->taken+=slot==SS_TAKEN;
            out->playable+=playable(&active,id);
        }
    });
}
