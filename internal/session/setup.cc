//go:build bts319 && linux && amd64 && cgo

#include "setup.h"
#include "world_bridge.hpp"
#include "info_bridge.hpp"
#include "CvInitCore.h"
#include "../gamecore/environment.hpp"
#include <cstdio>
using namespace x5info;

namespace {
using namespace x5world;
template<class T> x5_info_types rows(const Session& s,const char *list, const char *flag=nullptr) {
    auto &items=s.infos<T>(list);
    auto get=s.get<GetType>("_ZNK10CvInfoBase7getTypeEv");
    auto text=s.get<TextKey>("_ZNK10CvInfoBase14getTextKeyWideEv");
    auto find=s.get<Find>("_ZNK9CvGlobals20getInfoTypeForStringEPKcb");
    return snapshot(items,s.gc,get,text,find,flag?s.get<bool(*)(const T*)>(flag):nullptr);
}

void checkSetupCounts(const Session &s, CvInitCore &c, size_t no, size_t nv) {
    if(no!=static_cast<size_t>(s.gameOptionCount()) || nv!=static_cast<size_t>(c.getNumVictories()))
        throw std::runtime_error("setup option or victory count does not match InitCore");
}

void applySetupFlags(const Session &s, CvInitCore &c, x5_setup_toggle *options, size_t no,
                     x5_setup_toggle *victories, size_t nv) {
    auto setOption=s.get<void(*)(CvInitCore*,GameOptionTypes,bool)>("_ZN10CvInitCore9setOptionE15GameOptionTypesb");
    auto getOption=s.get<bool(*)(const CvInitCore*,GameOptionTypes)>("_ZNK10CvInitCore9getOptionE15GameOptionTypes");
    auto setVictory=s.get<void(*)(CvInitCore*,VictoryTypes,bool)>("_ZN10CvInitCore10setVictoryE12VictoryTypesb");
    auto getVictory=s.get<bool(*)(const CvInitCore*,VictoryTypes)>("_ZNK10CvInitCore10getVictoryE12VictoryTypes");
    for(size_t i=0;i<no;i++){
        auto idx=static_cast<GameOptionTypes>(i);setOption(&c,idx,options[i].enabled);options[i].enabled=getOption(&c,idx);
    }
    for(size_t i=0;i<nv;i++){
        auto idx=static_cast<VictoryTypes>(i);setVictory(&c,idx,victories[i].enabled);victories[i].enabled=getVictory(&c,idx);
    }
}
}
extern "C" int x5_prepare_cores_v1(void *mod,void *base,x5_failure *err){
    return run(mod,base,err,[](const Session& s){
        auto count=[&](const char *name) { return s.get<int(*)(CvGlobals*)>(name)(s.gc); };
        if(count("_ZN9CvGlobals21getNumGameOptionInfosEv")<s.gameOptionCount() ||
           count("_ZN9CvGlobals19getNumMPOptionInfosEv")<NUM_MPOPTION_TYPES)
            throw std::runtime_error("InitCore requires loaded enum-backed options");
        auto init=s.get<void(*)(CvInitCore*,GameMode)>("_ZN10CvInitCore4initE8GameMode");
        CvInitCore* cores[]={&s.core(),&s.core("_ZN9CvGlobals17getLoadedInitCoreEv"),&s.core("_ZN9CvGlobals14getIniInitCoreEv")};
        for(auto *c:cores) if(c->getMode()!=NO_GAMEMODE || c->getType()!=GAME_NONE)
            throw std::runtime_error("InitCore already prepared or in use");
        for(auto *c:cores){
            init(c,GAMEMODE_NORMAL);
            if(c->getMode()!=GAMEMODE_NORMAL || c->getType()!=GAME_NONE || c->getActivePlayer()!=NO_PLAYER)
                throw std::runtime_error("unexpected SDK normal InitCore state");
        }
    });
}
extern "C" int x5_setup_catalog_v1(void *mod,void *base,int32_t family,x5_info_types *out,x5_failure *err){
    *out={};
    return run(mod,base,err,[&](const Session& s){switch(family){
        case X5_WORLD: *out=rows<CvWorldInfo>(s,"_ZN9CvGlobals12getWorldInfoEv"); break;
        case X5_CLIMATE: *out=rows<CvClimateInfo>(s,"_ZN9CvGlobals14getClimateInfoEv"); break;
        case X5_SEA: *out=rows<CvSeaLevelInfo>(s,"_ZN9CvGlobals15getSeaLevelInfoEv"); break;
        case X5_ERA: *out=rows<CvEraInfo>(s,"_ZN9CvGlobals10getEraInfoEv"); break;
        case X5_SPEED: *out=rows<CvGameSpeedInfo>(s,"_ZN9CvGlobals16getGameSpeedInfoEv"); break;
        case X5_CIV: *out=rows<CvCivilizationInfo>(s,"_ZN9CvGlobals19getCivilizationInfoEv"); break;
        case X5_LEADER: *out=rows<CvLeaderHeadInfo>(s,"_ZN9CvGlobals17getLeaderHeadInfoEv"); break;
        case X5_HANDICAP: *out=rows<CvHandicapInfo>(s,"_ZN9CvGlobals15getHandicapInfoEv"); break;
        case X5_COLOR: *out=rows<CvPlayerColorInfo>(s,"_ZN9CvGlobals18getPlayerColorInfoEv"); break;
        case X5_OPTION: *out=rows<CvGameOptionInfo>(s,"_ZN9CvGlobals17getGameOptionInfoEv", "_ZNK16CvGameOptionInfo10getDefaultEv"); break;
        case X5_FORCE_CONTROL: *out=rows<CvForceControlInfo>(s,"_ZN9CvGlobals19getForceControlInfoEv"); break;
        case X5_VICTORY: *out=rows<CvVictoryInfo>(s,"_ZN9CvGlobals14getVictoryInfoEv", "_ZNK13CvVictoryInfo11isPermanentEv"); break;
        default: throw std::runtime_error("unknown setup Info family");
    }});
}
extern "C" int x5_setup_capacity_v1(void *mod,void *base,int32_t *out,x5_failure *err){
    return run(mod,base,err,[&](const Session& s){

        out[0]=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals18getMAX_CIV_PLAYERSEv")(s.gc);
        out[1]=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals16getMAX_CIV_TEAMSEv")(s.gc);out[2]=s.gameOptionCount();
    });
}
extern "C" int x5_setup_civ_v1(void *mod,void *base,int32_t civ,int32_t leader,int32_t *out,x5_failure *err){
    return run(mod,base,err,[&](const Session& s){
        auto *c=s.infos<CvCivilizationInfo>("_ZN9CvGlobals19getCivilizationInfoEv").at(civ);
        auto &leaders=s.infos<CvLeaderHeadInfo>("_ZN9CvGlobals17getLeaderHeadInfoEv");
        if(!c || leader<0 || size_t(leader)>=leaders.size()) throw std::runtime_error("invalid SDK civilization or leader");
        out[0]=s.get<bool(*)(const CvCivilizationInfo*)>("_ZNK18CvCivilizationInfo10isPlayableEv")(c);
        out[1]=s.get<bool(*)(const CvCivilizationInfo*)>("_ZNK18CvCivilizationInfo12isAIPlayableEv")(c);
        out[2]=s.get<bool(*)(const CvCivilizationInfo*,int)>("_ZNK18CvCivilizationInfo9isLeadersEi")(c,leader);
        out[3]=s.get<int(*)(const CvCivilizationInfo*)>("_ZNK18CvCivilizationInfo21getDefaultPlayerColorEv")(c);
    });
}

extern "C" int x5_setup_calendar_v1(void *mod,void *base,x5_setup_fields *f,int32_t *total,int32_t *percent,int32_t *start,x5_failure *err){
    return run(mod,base,err,[&](const Session& s){
        auto &core=s.core();
        const auto era=f->era<0?core.getEra():static_cast<EraTypes>(f->era);
        const auto speed=f->speed<0?core.getGameSpeed():static_cast<GameSpeedTypes>(f->speed);
        auto &e=s.get<CvEraInfo&(*)(CvGlobals*,EraTypes)>("_ZN9CvGlobals10getEraInfoE8EraTypes")(s.gc,era);
        auto &v=s.get<CvGameSpeedInfo&(*)(CvGlobals*,GameSpeedTypes)>("_ZN9CvGlobals16getGameSpeedInfoE14GameSpeedTypes")(s.gc,speed);
        *percent=s.get<int(*)(const CvEraInfo*)>("_ZNK9CvEraInfo15getStartPercentEv")(&e);
        *start=core.getGameTurn();
        int count=s.get<int(*)(const CvGameSpeedInfo*)>("_ZNK15CvGameSpeedInfo20getNumTurnIncrementsEv")(&v);
        auto at=s.get<GameTurnInfo&(*)(const CvGameSpeedInfo*,int)>("_ZNK15CvGameSpeedInfo15getGameTurnInfoEi");
        int64_t sum=0;
        for(int i=0;i<count;i++){
            sum+=at(&v,i).iNumGameTurnsPerIncrement;
            if(sum<INT32_MIN || sum>INT32_MAX)throw std::runtime_error("game speed overflows the SDK turn count");
        }
        *total=static_cast<int32_t>(sum);
    });
}
extern "C" int x5_setup_apply_v1(void *mod,void *base,x5_setup_fields *f,x5_setup_seat *seats,size_t n,
                                  x5_setup_toggle *options,size_t no,x5_setup_toggle *victories,size_t nv,x5_failure *err){
    return run(mod,base,err,[&](const Session& s){
        auto &c=s.core();
        if(c.getMode()!=GAMEMODE_NORMAL || c.getType()!=GAME_NONE || c.getActivePlayer()!=NO_PLAYER)
            throw std::runtime_error("new game requires a fresh normal InitCore");
        auto type=s.get<void(*)(CvInitCore*,GameType)>("_ZN10CvInitCore7setTypeE8GameType");
        auto choose=s.get<void(*)(CvInitCore*,PlayerTypes)>("_ZN10CvInitCore15setActivePlayerE11PlayerTypes");
        auto close=s.get<void(*)(CvInitCore*)>("_ZN10CvInitCore18closeInactiveSlotsEv");
        auto humans=s.get<int(*)(const CvInitCore*)>("_ZNK10CvInitCore12getNumHumansEv");
        auto defined=s.get<int(*)(const CvInitCore*)>("_ZNK10CvInitCore20getNumDefinedPlayersEv");
        auto human=s.get<bool(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore8getHumanE11PlayerTypes");
        auto setTeam=s.get<void(*)(CvInitCore*,PlayerTypes,TeamTypes)>("_ZN10CvInitCore7setTeamE11PlayerTypes9TeamTypes");
        auto getTeam=s.get<TeamTypes(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore7getTeamE11PlayerTypes");
        auto setCiv=s.get<void(*)(CvInitCore*,PlayerTypes,CivilizationTypes)>("_ZN10CvInitCore6setCivE11PlayerTypes17CivilizationTypes");
        auto getCiv=s.get<CivilizationTypes(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore6getCivE11PlayerTypes");
        auto setLeader=s.get<void(*)(CvInitCore*,PlayerTypes,LeaderHeadTypes)>("_ZN10CvInitCore9setLeaderE11PlayerTypes15LeaderHeadTypes");
        auto getLeader=s.get<LeaderHeadTypes(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore9getLeaderE11PlayerTypes");
        auto setColor=s.get<void(*)(CvInitCore*,PlayerTypes,PlayerColorTypes)>("_ZN10CvInitCore8setColorE11PlayerTypes16PlayerColorTypes");
        auto getColor=s.get<PlayerColorTypes(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore8getColorE11PlayerTypes");
        auto setHandicap=s.get<void(*)(CvInitCore*,PlayerTypes,HandicapTypes)>("_ZN10CvInitCore11setHandicapE11PlayerTypes13HandicapTypes");
        auto getHandicap=s.get<HandicapTypes(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore11getHandicapE11PlayerTypes");
        auto setNetID=s.get<void(*)(CvInitCore*,PlayerTypes,int)>("_ZN10CvInitCore8setNetIDE11PlayerTypesi");
        auto getNetID=s.get<int(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore8getNetIDE11PlayerTypes");
        auto setSlotStatus=s.get<void(*)(CvInitCore*,PlayerTypes,SlotStatus)>("_ZN10CvInitCore13setSlotStatusE11PlayerTypes10SlotStatus");
        auto getSlotStatus=s.get<SlotStatus(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore13getSlotStatusE11PlayerTypes");
        auto claim=s.get<SlotClaim(*)(const CvInitCore*,PlayerTypes)>("_ZNK10CvInitCore12getSlotClaimE11PlayerTypes");
        checkSetupCounts(s,c,no,nv);
        type(&c,GAME_SP_NEW);
        c.setWorldSize(static_cast<WorldSizeTypes>(f->world));
        if(f->climate>=0)c.setClimate(static_cast<ClimateTypes>(f->climate));
        if(f->sea>=0)c.setSeaLevel(static_cast<SeaLevelTypes>(f->sea));
        if(f->era>=0)c.setEra(static_cast<EraTypes>(f->era));
        if(f->speed>=0)c.setGameSpeed(static_cast<GameSpeedTypes>(f->speed));
        s.get<void(*)(CvInitCore*)>("_ZN10CvInitCore24resetAdvancedStartPointsEv")(&c);
        if(f->edited_points)c.setNumAdvancedStartPoints(f->points);
        f->points=c.getNumAdvancedStartPoints();
        c.setMaxTurns(f->max_turns);
        c.setMapRandSeed(f->map_seed); c.setSyncRandSeed(f->sync_seed);
        applySetupFlags(s,c,options,no,victories,nv);
        for(size_t i=0;i<n;i++){
            auto &seat=seats[i];auto id=static_cast<PlayerTypes>(seat.slot);
            setTeam(&c,id,static_cast<TeamTypes>(seat.team));
            setCiv(&c,id,static_cast<CivilizationTypes>(seat.civ));
            setLeader(&c,id,static_cast<LeaderHeadTypes>(seat.leader));
            setColor(&c,id,static_cast<PlayerColorTypes>(seat.color));
            if(seat.handicap>=0)setHandicap(&c,id,static_cast<HandicapTypes>(seat.handicap));
            setSlotStatus(&c,id,seat.human?SS_TAKEN:SS_COMPUTER);
            if(seat.human)setNetID(&c,id,0);
        }
        if(f->active>=0)choose(&c,static_cast<PlayerTypes>(f->active));
        close(&c);
        if(c.getType()!=GAME_SP_NEW || humans(&c)!=(f->active>=0?1:0) || defined(&c)!=int(n))
            throw std::runtime_error("SDK game type or assigned slot count mismatch");
        f->world=c.getWorldSize(); f->climate=c.getClimate(); f->sea=c.getSeaLevel(); f->era=c.getEra(); f->speed=c.getGameSpeed();
        f->max_turns=c.getMaxTurns();
        f->active=c.getActivePlayer(); f->map_seed=c.getMapRandSeed(); f->sync_seed=c.getSyncRandSeed();
        for(size_t i=0;i<n;i++){
            auto &seat=seats[i];auto id=static_cast<PlayerTypes>(seat.slot);
            if(getSlotStatus(&c,id)!=(seat.human?SS_TAKEN:SS_COMPUTER))throw std::runtime_error("SDK slot status mismatch");
            seat.team=getTeam(&c,id); seat.civ=getCiv(&c,id); seat.leader=getLeader(&c,id);seat.color=getColor(&c,id);
            seat.handicap=getHandicap(&c,id);seat.human=human(&c,id);seat.net=getNetID(&c,id);seat.claim=claim(&c,id);
        }
    });
}



extern "C" int x5_scenario_edit_v1(void *mod, void *base, int32_t active,
                                     int32_t speed, int32_t handicap, int32_t points,
                                     x5_setup_toggle *options, size_t no,
                                     x5_setup_toggle *victories, size_t nv, x5_failure *err) {
    return run(mod, base, err, [&](const Session &s) {
        auto &c = s.core();
        if (c.getType() != GAME_SP_SCENARIO || active < 0 || c.getActivePlayer() != active ||
            points < 0 || (no && !options) || (nv && !victories))
            throw std::runtime_error("invalid active scenario settings");
        checkSetupCounts(s, c, no, nv);
        if (!s.infos<CvGameSpeedInfo>("_ZN9CvGlobals16getGameSpeedInfoEv").at(speed) ||
            !s.infos<CvHandicapInfo>("_ZN9CvGlobals15getHandicapInfoEv").at(handicap))
            throw std::runtime_error("unavailable scenario speed or handicap");
        const auto id = static_cast<PlayerTypes>(active);
        auto setHandicap = s.get<void (*)(CvInitCore*, PlayerTypes, HandicapTypes)>(
            "_ZN10CvInitCore11setHandicapE11PlayerTypes13HandicapTypes");
        auto getHandicap = s.get<HandicapTypes (*)(const CvInitCore*, PlayerTypes)>(
            "_ZNK10CvInitCore11getHandicapE11PlayerTypes");
        c.setGameSpeed(static_cast<GameSpeedTypes>(speed));
        c.setNumAdvancedStartPoints(points);
        setHandicap(&c, id, static_cast<HandicapTypes>(handicap));
        applySetupFlags(s, c, options, no, victories, nv);
        if (c.getGameSpeed() != speed || c.getNumAdvancedStartPoints() != points ||
            getHandicap(&c, id) != handicap)
            throw std::runtime_error("SDK changed accepted scenario settings");
    });
}

extern "C" int32_t x5_unrestricted_option_v1(){return GAMEOPTION_LEAD_ANY_CIV;}

extern "C" int x5_option_visible_v1(void *module, void *base, int32_t index, int32_t *visible, x5_failure *err) {
    return run(module,base,err,[&](const Session &s){
        auto *info=s.infos<CvGameOptionInfo>("_ZN9CvGlobals17getGameOptionInfoEv").at(index);
        *visible=s.get<bool(*)(const CvGameOptionInfo*)>("_ZNK16CvGameOptionInfo10getVisibleEv")(info);
    });
}

extern "C" int x5_civilization_name_key(void *mod, void *base, int32_t civ, int field,
                                        const x5_wide **out, size_t *length, x5_failure *err) {
    return run(mod, base, err, [&](const Session& s) {
        auto *info = s.infos<CvCivilizationInfo>("_ZN9CvGlobals19getCivilizationInfoEv").at(civ);
        if (!info || (field != 0 && field != 1)) throw std::runtime_error("invalid civilization text field");
        auto key = s.get<const wchar_t *(*)(const CvCivilizationInfo *)>(field == 0 ?
            "_ZNK18CvCivilizationInfo22getShortDescriptionKeyEv" : "_ZNK18CvCivilizationInfo15getAdjectiveKeyEv")(info);
        if (!key) throw std::runtime_error("missing civilization text key");
        *out = reinterpret_cast<const x5_wide *>(key);
        *length = std::wcslen(key);
    });
}

extern "C" int x5_set_player_name(void *mod, void *base, int field, const x5_wide *value,
                                  size_t length, x5_failure *err) {
    return run(mod, base, err, [&](const Session& s) {
        auto &core = s.core();
        const char *setters[] = {
            "_ZN10CvInitCore13setLeaderNameE11PlayerTypesRK9CvWString",
            "_ZN10CvInitCore17setCivDescriptionE11PlayerTypesRK9CvWString",
            "_ZN10CvInitCore15setCivShortDescE11PlayerTypesRK9CvWString",
            "_ZN10CvInitCore15setCivAdjectiveE11PlayerTypesRK9CvWString"
        };
        if (core.getActivePlayer() == NO_PLAYER || field < 0 || size_t(field) >= std::size(setters) || !value || !length)
            throw std::runtime_error("invalid active player name");
        const CvWString text(std::wstring(reinterpret_cast<const wchar_t *>(value), length));
        s.get<void (*)(CvInitCore *, PlayerTypes, const CvWString &)>(setters[field])(&core, core.getActivePlayer(), text);
    });
}
