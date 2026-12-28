//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "ship_actions.h"
#include "CvGameAI.h"
#include "CvTeamAI.h"
#include "CvPlayerAI.h"
#include "CvCity.h"
#include "CvPlot.h"
#include <map>
#include "CvMessageControl.h"



extern "C" int x5_ship_action_v1(void *mod, void *base, int op, int32_t id,
        int32_t index, int32_t value, int32_t *out, x5_failure *error) {
    return x5world::run(mod,base,error,[&](const x5world::Session& s) {
        if(op==X5_SHIP_CATALOG) {
            *out=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals20getNumSpaceShipInfosEv")(s.gc);
            return;
        }
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto active=s.get<TeamTypes(*)(const CvGame*)>("_ZNK6CvGame13getActiveTeamEv")(&game);
        if(active<0 || active>=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals12getMAX_TEAMSEv")(s.gc))
            throw std::runtime_error("spaceship requires active team");
        auto &team=s.get<CvTeamAI&(*)(TeamTypes)>("_ZN8CvTeamAI13getTeamNonInlE9TeamTypes")(active);
        auto player=[&]() -> CvPlayerAI& {
            if(id<0 || id>=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc))
                throw std::runtime_error("spaceship player outside SDK");
            return s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(id));
        };
        auto project=[&](){
            if(id<0 || id>=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals18getNumProjectInfosEv")(s.gc))
                throw std::runtime_error("spaceship project outside SDK");
            return ProjectTypes(id);
        };
        switch(op) {
        case X5_SHIP_LAUNCHED:
            *out=s.get<bool(*)(const CvTeam*)>("_ZNK6CvTeam11hasLaunchedEv")(&team);
            break;
        case X5_SHIP_FINISHED_PART: case X5_SHIP_NEXT_PART:
            *out=s.get<int(*)(const CvTeam*,ProjectTypes,bool)>("_ZNK6CvTeam20getProjectPartNumberE12ProjectTypesb")(&team,project(),op==X5_SHIP_FINISHED_PART);
            break;
        case X5_SHIP_MAXED:
            *out=s.get<bool(*)(const CvTeam*,ProjectTypes)>("_ZNK6CvTeam23isProjectAndArtMaxedOutE12ProjectTypes")(&team,project());
            break;
        case X5_SHIP_DEFAULT:
            *out=s.get<int(*)(const CvTeam*,ProjectTypes)>("_ZNK6CvTeam24getProjectDefaultArtTypeE12ProjectTypes")(&team,project());
            break;
        case X5_SHIP_SET_DEFAULT:
            s.get<void(*)(CvTeam*,ProjectTypes,int)>("_ZN6CvTeam24setProjectDefaultArtTypeE12ProjectTypesi")(&team,project(),value);
            break;
        case X5_SHIP_ART: case X5_SHIP_SET_ART:
            if(index<0 || index>=s.get<int(*)(const CvTeam*,ProjectTypes)>("_ZNK6CvTeam15getProjectCountE12ProjectTypes")(&team,project()))
                throw std::runtime_error("spaceship part outside SDK");
            if(op==X5_SHIP_ART) {
                *out=s.get<int(*)(const CvTeam*,ProjectTypes,int)>("_ZNK6CvTeam17getProjectArtTypeE12ProjectTypesi")(&team,project(),index);
                break;
            }
            s.get<void(*)(CvTeam*,ProjectTypes,int,int)>("_ZN6CvTeam17setProjectArtTypeE12ProjectTypesii")(&team,project(),index,value);
            break;
        case X5_SHIP_FINALIZE_ART:
            s.get<void(*)(CvTeam*)>("_ZN6CvTeam23finalizeProjectArtTypesEv")(&team);
            break;
        case X5_SHIP_TEAM: *out=active; break;
        case X5_SHIP_MAX_CIV_PLAYERS:
            *out=s.get<int(*)(const CvGlobals*)>("_ZNK9CvGlobals16getMaxCivPlayersEv")(s.gc);
            break;
        case X5_SHIP_PLAYER_TEAM:
            *out=s.get<TeamTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer7getTeamEv")(&player());
            break;
        case X5_SHIP_CLEAR:
            s.get<void(*)(CvPlayer*)>("_ZN8CvPlayer20clearSpaceShipPopupsEv")(&player());
            break;
        case X5_SHIP_ACTIVE_PLAYER:
            *out=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
            break;
        case X5_SHIP_VICTORY:
            *out=s.get<VictoryTypes(*)(const CvGame*)>("_ZNK6CvGame15getSpaceVictoryEv")(&game);
            break;
        case X5_SHIP_SEND: {
            auto &messages=s.get<CvMessageControl&(*)()>("_ZN16CvMessageControl11getInstanceEv")();
            s.get<void(*)(CvMessageControl*,PlayerTypes,VictoryTypes)>("_ZN16CvMessageControl10sendLaunchE11PlayerTypes12VictoryTypes")(&messages,PlayerTypes(id),VictoryTypes(index));
            break;
        }
        default: throw std::runtime_error("unknown spaceship SDK operation");
        }
    });
}



extern "C" int x5_launch_read_v1(void *mod, void *base, int32_t id, x5_launch_origin *origin,
                                    x5_launch_part *parts, size_t capacity, x5_failure *error) {
    return x5world::run(mod,base,error,[&](const x5world::Session& s) {
        if(id<0 || id>=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc))
            throw std::runtime_error("launch player outside SDK");
        auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(id));
        auto t=s.get<TeamTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer7getTeamEv")(&player);
        if(t<0 || t>=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals12getMAX_TEAMSEv")(s.gc))
            throw std::runtime_error("launch team outside SDK");
        auto &team=s.get<CvTeamAI&(*)(TeamTypes)>("_ZN8CvTeamAI13getTeamNonInlE9TeamTypes")(t);
        *origin={};
        auto *city=s.get<CvCity*(*)(const CvPlayer*)>("_ZNK8CvPlayer14getCapitalCityEv")(&player);
        if(city) {
            auto *plot=s.get<CvPlot*(*)(const CvCity*)>("_ZNK6CvCity4plotEv")(city);
            if(!plot) throw std::runtime_error("launch capital missing plot");
            auto point=s.get<NiPoint3(*)(const CvPlot*)>("_ZNK6CvPlot8getPointEv")(plot);
            origin->x=point.x; origin->y=point.y; origin->z=point.z;
        }
        using Projects=std::map<ProjectTypes,int>;
        Projects completed;
        s.get<void(*)(const CvTeam*,Projects&)>("_ZNK6CvTeam29getCompletedSpaceshipProjectsERSt3mapI12ProjectTypesiSt4lessIS1_ESaISt4pairIKS1_iEEE")(&team,completed);
        auto art=s.get<int(*)(const CvTeam*,ProjectTypes,int)>("_ZNK6CvTeam17getProjectArtTypeE12ProjectTypesi");
        for(auto [project,count]:completed) {
            if(count<0 || size_t(count)>SIZE_MAX-origin->count) throw std::runtime_error("invalid launch part count");
            if(parts) {
                if(origin->count+size_t(count)>capacity) throw std::runtime_error("launch parts changed during read");
                for(int i=0;i<count;++i)
                    parts[origin->count+i]={int32_t(project),i,art(&team,project,i)};
            }
            origin->count+=size_t(count);
        }
    });
}
