//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "portrait.h"
#include "CvGameAI.h"
#include "CvTeamAI.h"

extern "C" int x5_ship_request_v1(void *mod, void *base, int32_t project,
        int *part, int *rows, x5_failure *error) {
    return x5world::run(mod,base,error,[&](const x5world::Session& s) {
        const int count=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals18getNumProjectInfosEv")(s.gc);
        if(project<0 || project>=count)throw std::runtime_error("spaceship project outside active catalog");
        const auto& game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        const auto id=s.get<TeamTypes(*)(const CvGame*)>("_ZNK6CvGame13getActiveTeamEv")(&game);
        if(id<0 || id>=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals12getMAX_TEAMSEv")(s.gc))
            throw std::runtime_error("spaceship preview has no active team");
        auto& team=s.get<CvTeamAI&(*)(TeamTypes)>("_ZN8CvTeamAI13getTeamNonInlE9TeamTypes")(id);
        *part=s.get<int(*)(const CvTeam*,ProjectTypes,bool)>("_ZNK6CvTeam20getProjectPartNumberE12ProjectTypesb")(&team,ProjectTypes(project),false);
        *rows=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals20getNumSpaceShipInfosEv")(s.gc);
    });
}
extern "C" int x5_ship_rows_v2(void *mod,void *base,x5_ship_row *out,int count,x5_failure *error) {
    return x5world::run(mod,base,error,[&](const x5world::Session& s) {
        const auto& rows=s.infos<CvSpaceShipInfo>("_ZN9CvGlobals16getSpaceShipInfoEv");
        if(count<=0 || size_t(count)!=rows.size())throw std::runtime_error("spaceship catalog changed or empty");
        auto type=s.get<SpaceShipInfoTypes(*)(CvSpaceShipInfo*)>("_ZN15CvSpaceShipInfo20getSpaceShipInfoTypeEv");
        auto project=s.get<ProjectTypes(*)(CvSpaceShipInfo*)>("_ZN15CvSpaceShipInfo14getProjectTypeEv");
        auto part=s.get<int(*)(CvSpaceShipInfo*)>("_ZN15CvSpaceShipInfo13getPartNumberEv");
        auto art=s.get<int(*)(CvSpaceShipInfo*)>("_ZN15CvSpaceShipInfo10getArtTypeEv");
        auto axis=s.get<AxisTypes(*)(CvSpaceShipInfo*)>("_ZN15CvSpaceShipInfo15getCameraUpAxisEv");
        auto event=s.get<int(*)(CvSpaceShipInfo*)>("_ZN15CvSpaceShipInfo12getEventCodeEv");
        auto file=s.get<const char*(*)(CvSpaceShipInfo*)>("_ZN15CvSpaceShipInfo14getProjectNameEv");
        auto node=s.get<const char*(*)(CvSpaceShipInfo*)>("_ZN15CvSpaceShipInfo11getNodeNameEv");
        for(int i=0;i<count;++i){
            auto *row=rows[i];if(!row)throw std::runtime_error("empty spaceship catalog entry");
            out[i]={type(row),project(row),part(row),art(row),axis(row),event(row),file(row),node(row)};
        }
    });
}
