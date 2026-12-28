//go:build bts319 && linux && amd64 && cgo

#include "saved_team.h"
#include "world_bridge.hpp"
#include "save_input.hpp"
#include "CvTeamAI.h"
#ifdef X5_SDK_SAVE_SCHEMA
#include "save/x5_saved_team.inc"
#endif
using namespace x5world;

extern "C" int x5_saved_team_schema_v1(void *module,void *base,x5_team_schema *out,x5_failure *error) {
    return run(module,base,error,[&](const Session& sdk) {
        auto count=[&](const char *name){return sdk.get<int(*)(CvGlobals*)>(name)(sdk.gc);};
        out->teams=count("_ZN9CvGlobals12getMAX_TEAMSEv");
        if(out->teams<=0) throw std::runtime_error("active provider has no team slots");
        out->commerce=NUM_COMMERCE_TYPES;
        out->domains=NUM_DOMAIN_TYPES;
        out->yields=NUM_YIELD_TYPES;
        out->vote_sources=count("_ZN9CvGlobals21getNumVoteSourceInfosEv");
        out->victories=count("_ZN9CvGlobals18getNumVictoryInfosEv");
        out->routes=count("_ZN9CvGlobals16getNumRouteInfosEv");
        out->projects=count("_ZN9CvGlobals18getNumProjectInfosEv");
        out->unit_classes=count("_ZN9CvGlobals20getNumUnitClassInfosEv");
        out->building_classes=count("_ZN9CvGlobals24getNumBuildingClassInfosEv");
        out->buildings=count("_ZN9CvGlobals19getNumBuildingInfosEv");
        out->techs=count("_ZN9CvGlobals15getNumTechInfosEv");
        out->terrains=count("_ZN9CvGlobals18getNumTerrainInfosEv");
        out->improvements=count("_ZN9CvGlobals22getNumImprovementInfosEv");
        out->bonuses=count("_ZN9CvGlobals16getNumBonusInfosEv");
#ifdef X5_SDK_SAVE_SCHEMA
        out->players=count("_ZN9CvGlobals14getMAX_PLAYERSEv");
        saved_team_fields(out,sdk);
        if(out->plot_memory) {
            auto& map=sdk.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(sdk.gc);
            out->plots=sdk.get<int(*)(const CvMap*)>("_ZNK5CvMap8numPlotsEv")(&map);
        }
#endif
    });
}

extern "C" int x5_read_saved_team_v1(void *module,void *base,int32_t id,uintptr_t token,x5_loaded_team *out,x5_failure *error) {
    return run(module,base,error,[&](const Session& sdk) {
        const int count=sdk.get<int(*)(CvGlobals*)>("_ZN9CvGlobals12getMAX_TEAMSEv")(sdk.gc);
        if(id<0 || id>=count) throw std::runtime_error("invalid loaded team slot");
        auto& team=sdk.get<CvTeamAI&(*)(TeamTypes)>("_ZN8CvTeamAI13getTeamNonInlE9TeamTypes")(static_cast<TeamTypes>(id));
        x5save::Input input(token);
        sdk.get<void(*)(CvTeamAI*,FDataStreamBase*)>("_ZN8CvTeamAI4readEP15FDataStreamBase")(&team,&input);
        if(sdk.get<TeamTypes(*)(const CvTeam*)>("_ZNK6CvTeam5getIDEv")(&team)!=id)
            throw std::runtime_error("SDK team identity differs after restore");
        out->members=sdk.get<int(*)(const CvTeam*)>("_ZNK6CvTeam13getNumMembersEv")(&team);
        out->population=sdk.get<int(*)(const CvTeam*,bool)>("_ZNK6CvTeam18getTotalPopulationEb")(&team,false);
        out->cities=sdk.get<int(*)(const CvTeam*)>("_ZNK6CvTeam12getNumCitiesEv")(&team);
        out->alive=sdk.get<bool(*)(const CvTeam*)>("_ZNK6CvTeam7isAliveEv")(&team);
        const int techs=sdk.get<int(*)(CvGlobals*)>("_ZN9CvGlobals15getNumTechInfosEv")(sdk.gc);
        auto known=sdk.get<bool(*)(const CvTeam*,TechTypes)>("_ZNK6CvTeam9isHasTechE9TechTypes");
        for(int i=0;i<techs;++i) out->known_techs+=known(&team,static_cast<TechTypes>(i));
    });
}
