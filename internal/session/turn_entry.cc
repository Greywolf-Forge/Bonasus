//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "turn_entry.h"
#include "CvGameAI.h"
#include "CvPlayerAI.h"
#include "CvMap.h"
#include "CvPopupInfo.h"

extern "C" int x5_turn_entry_v1(void *mod,void *base,int32_t phase,x5_turn_entry *v,x5_failure *err){
 return x5world::run(mod,base,err,[&](const x5world::Session& s){
    auto &g=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
    auto player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes");
    const int slots=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
    switch(phase){
    case X5_T_GRAPHICS:{
        v->graphics=s.get<bool(*)(const CvGlobals*)>("_ZNK9CvGlobals21IsGraphicsInitializedEv")(s.gc);
        auto setup=s.get<void(*)(CvPlayer*)>("_ZN8CvPlayer14setupGraphicalEv");
        for(int id=0;id<slots;++id)setup(&player(static_cast<PlayerTypes>(id)));
        auto &map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
        s.get<void(*)(CvMap*)>("_ZN5CvMap14setupGraphicalEv")(&map);
        v->dirty=s.get<int(*)(const CvGlobals*)>("_ZNK9CvGlobals27getNUM_INTERFACE_DIRTY_BITSEv")(s.gc);
        v->active=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&g);
        return;}
    case X5_T_SELECTION:
        if(v->active!=NO_PLAYER)s.get<void(*)(const CvGame*)>("_ZNK6CvGame13initSelectionEv")(&g);
        return;
    case X5_T_STATISTICS:{
        auto &core=s.core();
        if(core.getStatReporting())throw std::runtime_error("statistics reporting transport is unavailable");
        s.get<void(*)(CvInitCore*)>("_ZN10CvInitCore19reopenInactiveSlotsEv")(&core);
        return;}
    case X5_T_CLOCK:{
        const uint32_t now=timeGetTime();
        s.get<void(*)(CvGame*,uint32_t)>("_ZN6CvGame14setInitialTimeEj")(&g,now);
        auto set=s.get<void(*)(CvPlayer*,uint32_t)>("_ZN8CvPlayer12setStartTimeEj");
        auto get=s.get<uint32_t(*)(const CvPlayer*)>("_ZNK8CvPlayer12getStartTimeEv");
        for(int id=0;id<slots;++id)set(&player(static_cast<PlayerTypes>(id)),now);
        for(int id=0;id<slots;++id)if(get(&player(static_cast<PlayerTypes>(id)))!=now)throw std::runtime_error("inconsistent SDK player clock");
        v->millis=s.get<uint32_t(*)(CvGame*)>("_ZN6CvGame14getInitialTimeEv")(&g);
        if(v->millis!=now)throw std::runtime_error("inconsistent SDK game clock");
        v->turn=s.get<int(*)(CvGame*)>("_ZN6CvGame11getGameTurnEv")(&g);
        v->slice=s.get<int(*)(const CvGame*)>("_ZNK6CvGame12getTurnSliceEv")(&g);
        v->elapsed=s.get<int(*)(const CvGame*)>("_ZNK6CvGame19getElapsedGameTurnsEv")(&g);
        v->active_turns=s.get<int(*)(CvGame*)>("_ZN6CvGame20getNumGameTurnActiveEv")(&g);
        return;}
    default:throw std::runtime_error("unknown turn setup phase");
    }
 });
}

extern "C" int x5_pending_popups_v1(void *mod,void *base,x5_pending_popups *out,x5_failure *err){
 return x5world::run(mod,base,err,[&](const x5world::Session& s){
    auto player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes");
    const int slots=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
    auto popups=s.get<const CvPopupQueue&(*)(const CvPlayer*)>("_ZNK8CvPlayer9getPopupsB5cxx11Ev");
    auto kind=s.get<ButtonPopupTypes(*)(const CvPopupInfo*)>("_ZNK11CvPopupInfo18getButtonPopupTypeEv");
    auto text=s.get<const CvWString&(*)(const CvPopupInfo*)>("_ZNK11CvPopupInfo7getTextEv");
    auto data1=s.get<int(*)(const CvPopupInfo*)>("_ZNK11CvPopupInfo8getData1Ev");
    auto data2=s.get<int(*)(const CvPopupInfo*)>("_ZNK11CvPopupInfo8getData2Ev");
    auto data3=s.get<int(*)(const CvPopupInfo*)>("_ZNK11CvPopupInfo8getData3Ev");
    std::vector<x5_pending_popup> rows;
    for(int i=0;i<slots;++i){
        for(auto *popup:popups(&player(static_cast<PlayerTypes>(i)))){
            if(!popup)throw std::runtime_error("null popup in SDK player queue");
            const auto &v=text(popup);
            rows.push_back({i,kind(popup),data1(popup),data2(popup),data3(popup),reinterpret_cast<const x5_wide*>(v.c_str()),v.size()});
        }
    }
    auto result=std::make_unique<x5_pending_popup[]>(rows.size());
    std::copy(rows.begin(),rows.end(),result.get());*out={result.release(),rows.size()};
 });
}
extern "C" void x5_free_popups_v1(x5_pending_popup *rows){delete[] rows;}

extern "C" int x5_player_option_default_v1(void *module, void *base, int index, int *value, x5_failure *error) {
    return x5world::run(module, base, error, [&](const x5world::Session &s) {
        const auto count = s.get<int (*)(const CvGlobals *)>("_ZNK9CvGlobals23getNumPlayerOptionInfosEv")(s.gc);
        if (index < 0 || index >= count)
            throw std::runtime_error("player option outside active SDK info rows");
        auto &info = s.get<CvPlayerOptionInfo &(*)(CvGlobals *, PlayerOptionTypes)>(
            "_ZN9CvGlobals19getPlayerOptionInfoE17PlayerOptionTypes")(s.gc, static_cast<PlayerOptionTypes>(index));
        *value = s.get<bool (*)(const CvPlayerOptionInfo *)>("_ZNK18CvPlayerOptionInfo10getDefaultEv")(&info);
    });
}

extern "C" int x5_graphic_option_default_v1(void *module, void *base, int index, int *value, x5_failure *error) {
    return x5world::run(module, base, error, [&](const x5world::Session &s) {
        const auto count = s.get<int (*)(const CvGlobals *)>("_ZNK9CvGlobals20getNumGraphicOptionsEv")(s.gc);
        if (index < 0 || index >= count)
            throw std::runtime_error("graphic option outside active SDK info rows");
        auto &info = s.get<CvGraphicOptionInfo &(*)(CvGlobals *, GraphicOptionTypes)>(
            "_ZN9CvGlobals20getGraphicOptionInfoE18GraphicOptionTypes")(s.gc, static_cast<GraphicOptionTypes>(index));
        *value = s.get<bool (*)(const CvGraphicOptionInfo *)>("_ZNK19CvGraphicOptionInfo10getDefaultEv")(&info);
    });
}

extern "C" int x5_set_player_option_v2(void *mod, void *base, int32_t player, int index, int value, x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &s) {
        if (index < 0 || index >= NUM_PLAYEROPTION_TYPES)
            throw std::runtime_error("player option outside this SDK's storage");
        auto &game = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
        if (player < 0 || player >= s.playerCount())
            throw std::runtime_error("invalid SDK player for player option");
        const auto id = static_cast<PlayerTypes>(player);
        if (s.get<bool (*)(const CvGame *)>("_ZNK6CvGame17isGameMultiPlayerEv")(&game))
            throw std::runtime_error("multiplayer option transport is unavailable");
        auto &p = s.get<CvPlayerAI &(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(id);
        const auto option = static_cast<PlayerOptionTypes>(index);
        s.get<void (*)(CvPlayer *, PlayerOptionTypes, bool)>("_ZN8CvPlayer9setOptionE17PlayerOptionTypesb")(
            &p, option, value != 0);
        if (s.get<bool (*)(const CvPlayer *, PlayerOptionTypes)>(
                "_ZNK8CvPlayer8isOptionE17PlayerOptionTypes")(&p, option) != (value != 0))
            throw std::runtime_error("SDK player rejected option");
    });
}
extern "C" int x5_inspect_slice_v1(void *mod, void *base, int advance, x5_turn_slice *out, x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &s) {
        auto &g = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
        if (advance) s.get<void (*)(CvGame *)>("_ZN6CvGame6updateEv")(&g);
        out->turn = s.get<int (*)(CvGame *)>("_ZN6CvGame11getGameTurnEv")(&g);
        out->elapsed = s.get<int (*)(const CvGame *)>("_ZNK6CvGame19getElapsedGameTurnsEv")(&g);
        out->slice = s.get<int (*)(const CvGame *)>("_ZNK6CvGame12getTurnSliceEv")(&g);
        out->active_turns = s.get<int (*)(CvGame *)>("_ZN6CvGame20getNumGameTurnActiveEv")(&g);
        auto id = s.get<PlayerTypes (*)(const CvGame *)>("_ZNK6CvGame15getActivePlayerEv")(&g);
        out->local = id;
        out->game_state = s.get<GameStateTypes (*)(const CvGame *)>("_ZNK6CvGame12getGameStateEv")(&g);
        out->game_over = out->game_state == GAMESTATE_OVER;
        out->world_cities = s.get<int (*)(const CvGame *)>("_ZNK6CvGame12getNumCitiesEv")(&g);
        out->winner = s.get<TeamTypes (*)(const CvGame *)>("_ZNK6CvGame9getWinnerEv")(&g);
        out->victory = s.get<VictoryTypes (*)(const CvGame *)>("_ZNK6CvGame10getVictoryEv")(&g);
        out->humans = s.get<int (*)(const CvGame *)>("_ZNK6CvGame22countHumanPlayersAliveEv")(&g);
        out->local_advanced_points = -1;
        out->local_team = -1;
        out->local_known = out->local_human = out->local_alive = 0;
        if (id != NO_PLAYER) {
            auto &p =
                s.get<CvPlayerAI &(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(id);
            out->local_human = s.get<bool (*)(const CvPlayer *)>("_ZNK8CvPlayer7isHumanEv")(&p);
            out->local_alive = s.get<bool (*)(const CvPlayer *)>("_ZNK8CvPlayer7isAliveEv")(&p);
            out->local_team = s.get<TeamTypes (*)(const CvPlayer *)>("_ZNK8CvPlayer7getTeamEv")(&p);
            out->local_known = 1;
            out->local_advanced_points = s.get<int (*)(const CvPlayer *)>("_ZNK8CvPlayer22getAdvancedStartPointsEv")(&p);
            out->local_turn = s.get<bool (*)(const CvPlayer *)>("_ZNK8CvPlayer12isTurnActiveEv")(&p);
            out->cities = s.get<int (*)(const CvPlayer *)>("_ZNK8CvPlayer12getNumCitiesEv")(&p);
            out->units = s.get<int (*)(const CvPlayer *)>("_ZNK8CvPlayer11getNumUnitsEv")(&p);
        }
    });
}
