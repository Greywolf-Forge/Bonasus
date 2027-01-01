//go:build bts319 && linux && amd64 && cgo

#include "players.h"
#include "world_bridge.hpp"
#include "CvPlayerAI.h"
#include "CvTeamAI.h"
static_assert(int(SelectionButtons_DIRTY_BIT)==X5_SELECTION_BUTTONS_DIRTY);
using namespace x5world;
namespace {
void read_slots(const Session& s, x5_roster& r) {
    auto value = [&](const char *name) { return s.get<int(*)(CvGlobals*)>(name)(s.gc); };
    r.players = value("_ZN9CvGlobals14getMAX_PLAYERSEv");
    r.teams = value("_ZN9CvGlobals12getMAX_TEAMSEv");
    r.civ_players = value("_ZN9CvGlobals18getMAX_CIV_PLAYERSEv");
    r.barbarian = value("_ZN9CvGlobals19getBARBARIAN_PLAYEREv");
    r.barb_team = value("_ZN9CvGlobals17getBARBARIAN_TEAMEv");
    if (r.civ_players < 0 || r.civ_players > r.players ||
        r.barbarian < 0 || r.barbarian >= r.players || r.barb_team < 0 || r.barb_team >= r.teams)
        throw std::runtime_error("inconsistent SDK slot catalog");
}
}
extern "C" int x5_roster_slots_v1(void *mod,void *base,x5_roster *r,x5_failure *err) {
    return run(mod,base,err,[&](const Session& s){ read_slots(s,*r); });
}
extern "C" int x5_roster_v1(void *mod,void *base,x5_roster *r,x5_failure *err){
    return run(mod,base,err,[&](const Session& s){
        read_slots(s,*r);
        auto define=s.get<int(*)(const CvGlobals*,const char*)>("_ZNK9CvGlobals12getDefineINTEPKc");
        r->barb_civ=define(s.gc,"BARBARIAN_CIVILIZATION");
        r->barb_leader=define(s.gc,"BARBARIAN_LEADER");
        r->barb_handicap=define(s.gc,"BARBARIAN_HANDICAP");
        const auto &civs=s.infos<CvCivilizationInfo>("_ZN9CvGlobals19getCivilizationInfoEv");
        const auto &leaders=s.infos<CvLeaderHeadInfo>("_ZN9CvGlobals17getLeaderHeadInfoEv");
        const auto &handicaps=s.infos<CvHandicapInfo>("_ZN9CvGlobals15getHandicapInfoEv");
        const auto &colors=s.infos<CvPlayerColorInfo>("_ZN9CvGlobals18getPlayerColorInfoEv");
        if(r->barb_civ<0 || size_t(r->barb_civ)>=civs.size() || r->barb_leader<0 || size_t(r->barb_leader)>=leaders.size() ||
           r->barb_handicap<0 || size_t(r->barb_handicap)>=handicaps.size() || colors.size()>INT32_MAX)
            throw std::runtime_error("barbarian defaults outside active SDK families");
        r->colors=static_cast<int>(colors.size());
        r->barb_color=s.get<int(*)(const CvCivilizationInfo*)>("_ZNK18CvCivilizationInfo21getDefaultPlayerColorEv")(civs[r->barb_civ]);
        if(r->barb_color<0 || r->barb_color>=r->colors)
            throw std::runtime_error("inconsistent SDK player, team or palette ABI");
    });
}
extern "C" int x5_color_plan_v1(void *mod,void *base,int32_t *colors,int32_t count,x5_failure *err){
    return run(mod,base,err,[&](const Session& s){
        if(count!=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals18getMAX_CIV_PLAYERSEv")(s.gc)) throw std::runtime_error("incorrect player color capacity");
        auto color=s.get<PlayerColorTypes(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore8getColorE11PlayerTypes");
        auto civ=s.get<CivilizationTypes(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore6getCivE11PlayerTypes");
        auto status=s.get<SlotStatus(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore13getSlotStatusE11PlayerTypes");
        auto def=s.get<int(*)(const CvCivilizationInfo*)>("_ZNK18CvCivilizationInfo21getDefaultPlayerColorEv");
        const auto &civs=s.infos<CvCivilizationInfo>("_ZN9CvGlobals19getCivilizationInfoEv");
        auto &core=s.core();
        for(int i=0;i<count;i++){
            auto id=static_cast<PlayerTypes>(i);colors[i]=color(&core,id);auto st=status(&core,id);
            if(colors[i]==NO_PLAYERCOLOR && (st==SS_TAKEN || st==SS_COMPUTER))colors[i]=def(civs.at(civ(&core,id)));
        }
    });
}
extern "C" int x5_team_init_v1(void *mod,void *base,int32_t id,x5_failure *err){
    return run(mod,base,err,[&](const Session&s){
        if(id<0 || id>=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals12getMAX_TEAMSEv")(s.gc))throw std::runtime_error("invalid team slot");
        auto index=static_cast<TeamTypes>(id);
        auto &team=s.get<CvTeamAI&(*)(TeamTypes)>("_ZN8CvTeamAI13getTeamNonInlE9TeamTypes")(index);
        s.get<void(*)(CvTeam*,TeamTypes)>("_ZN6CvTeam4initE9TeamTypes")(&team,index);
        if(s.get<TeamTypes(*)(const CvTeam*)>("_ZNK6CvTeam5getIDEv")(&team)!=index)throw std::runtime_error("SDK team identity mismatch");
    });
}
extern "C" int x5_player_init_v1(void *mod,void *base,int32_t slot,int32_t color,const x5_roster *r,x5_player *out,x5_failure *err){
    return run(mod,base,err,[&](const Session&s){
        if(slot<0 || slot>=r->players)throw std::runtime_error("invalid player slot");
        auto id=static_cast<PlayerTypes>(slot);
        auto &core=s.core();
        auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(id);
        if(slot==r->barbarian){
            s.get<void(*)(CvInitCore*,PlayerTypes,TeamTypes)>("_ZN10CvInitCore7setTeamE11PlayerTypes9TeamTypes")(&core,id,static_cast<TeamTypes>(r->barb_team));
            s.get<void(*)(CvInitCore*,PlayerTypes,SlotStatus)>("_ZN10CvInitCore13setSlotStatusE11PlayerTypes10SlotStatus")(&core,id,SS_COMPUTER);
            s.get<void(*)(CvInitCore*,PlayerTypes,int)>("_ZN10CvInitCore8setNetIDE11PlayerTypesi")(&core,id,-1);
            s.get<void(*)(CvInitCore*,PlayerTypes,HandicapTypes)>("_ZN10CvInitCore11setHandicapE11PlayerTypes13HandicapTypes")(&core,id,static_cast<HandicapTypes>(r->barb_handicap));
            s.get<void(*)(CvInitCore*,PlayerTypes,CivilizationTypes)>("_ZN10CvInitCore6setCivE11PlayerTypes17CivilizationTypes")(&core,id,static_cast<CivilizationTypes>(r->barb_civ));
            s.get<void(*)(CvInitCore*,PlayerTypes,LeaderHeadTypes)>("_ZN10CvInitCore9setLeaderE11PlayerTypes15LeaderHeadTypes")(&core,id,static_cast<LeaderHeadTypes>(r->barb_leader));
            color=r->barb_color;
        }


        if (slot < r->civ_players || slot == r->barbarian)
            s.get<void(*)(CvInitCore*,PlayerTypes,PlayerColorTypes)>("_ZN10CvInitCore8setColorE11PlayerTypes16PlayerColorTypes")(&core,id,static_cast<PlayerColorTypes>(color));
        s.get<void(*)(CvPlayer*,PlayerTypes)>("_ZN8CvPlayer4initE11PlayerTypes")(&player,id);
        out->slot=s.get<PlayerTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer5getIDEv")(&player);
        out->alive=s.get<bool(*)(const CvPlayer*)>("_ZNK8CvPlayer7isAliveEv")(&player);
        out->human=s.get<bool(*)(const CvPlayer*)>("_ZNK8CvPlayer7isHumanEv")(&player);
        out->team=s.get<TeamTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer7getTeamEv")(&player);
        out->civ=s.get<CivilizationTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer19getCivilizationTypeEv")(&player);
        out->leader=s.get<LeaderHeadTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer13getLeaderTypeEv")(&player);
        out->color=s.get<PlayerColorTypes(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore8getColorE11PlayerTypes")(&core,id);
        if (out->alive && (out->color < 0 || out->color >= r->colors))
            throw std::runtime_error("invalid SDK color for live player "+std::to_string(slot));
        out->gold=s.get<int(*)(const CvPlayer*)>("_ZNK8CvPlayer7getGoldEv")(&player);
        out->cities=s.get<int(*)(const CvPlayer*)>("_ZNK8CvPlayer12getNumCitiesEv")(&player);
        out->units=s.get<int(*)(const CvPlayer*)>("_ZNK8CvPlayer11getNumUnitsEv")(&player);
        if(out->slot!=slot || out->cities || out->units)throw std::runtime_error("unexpected original pre-map player state");
    });
}
