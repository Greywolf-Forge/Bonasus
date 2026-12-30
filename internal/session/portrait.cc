//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "portrait.h"
#include "unit_portrait_source.h"
#include "CvArtFileMgr.h"
#include "CvGameAI.h"
#include "CvPlayerAI.h"
#include "CvUnit.h"
#include "CvRandom.h"

extern "C" int x5_portrait_context_v1(void *mod,void *base,x5_portrait_context *v,x5_failure *e){
    return x5world::run(mod,base,e,[&](const x5world::Session& s){
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        v->active=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        v->alternate=s.get<int(*)(const CvGlobals*)>("_ZNK9CvGlobals16getMaxCivPlayersEv")(s.gc);
        v->civilizations=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals23getNumCivilizationInfosEv")(s.gc);
    });
}
extern "C" int x5_async_draw_v1(void *mod,void *base,uint16_t bound,uint16_t *value,x5_failure *e){
    return x5world::run(mod,base,e,[&](const x5world::Session& s){
        auto &random=s.get<CvRandom&(*)(CvGlobals*)>("_ZN9CvGlobals12getASyncRandEv")(s.gc);
        *value=s.get<unsigned short(*)(CvRandom*,unsigned short,const char*)>("_ZN8CvRandom3getEtPKc")(&random,bound,nullptr);
    });
}
extern "C" int x5_portrait_primary_v1(void *mod,void *base,int from_civ,int id,int32_t *primary,x5_failure *e){
    return x5world::run(mod,base,e,[&](const x5world::Session& s){
        PlayerColorTypes palette;
        if(from_civ){
            const auto *civ=s.infos<CvCivilizationInfo>("_ZN9CvGlobals19getCivilizationInfoEv").at(id);
            if(!civ)throw std::runtime_error("empty private palette civilization");
            palette=s.get<PlayerColorTypes(*)(const CvCivilizationInfo*)>("_ZNK18CvCivilizationInfo21getDefaultPlayerColorEv")(civ);
        }else{
            const int count=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
            if(id<0 || id>=count)throw std::runtime_error("palette player outside SDK slots");
            const auto &p=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(id));
            palette=s.get<PlayerColorTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer14getPlayerColorEv")(&p);
        }
        const auto *row=s.infos<CvPlayerColorInfo>("_ZN9CvGlobals18getPlayerColorInfoEv").at(palette);
        if(!row)throw std::runtime_error("empty portrait palette");
        *primary=s.get<ColorTypes(*)(const CvPlayerColorInfo*)>("_ZNK17CvPlayerColorInfo19getColorTypePrimaryEv")(row);
    });
}

static bool rosterReady(const x5world::Session& s) {
#ifdef X5_ROSTER_READY
    return s.get<bool(*)()>("_ZN10CvPlayerAI21areStaticsInitializedEv")();
#else
    return *s.get<CvPlayerAI**>("_ZN10CvPlayerAI10m_aPlayersE") != nullptr;
#endif
}



static x5_live_unit_portrait_source livePortraitSource(const x5world::Session &s, int32_t owner, int32_t id) {
    const int slots = s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
    if (owner < 0 || owner >= slots || id < 0)
        throw std::runtime_error("invalid unit portrait owner or ID");
    if (!rosterReady(s))
        throw std::runtime_error("SDK player roster is not initialized");
    const auto *u = s.get<CvUnit*(*)(IDInfo)>("_Z7getUnit6IDInfo")(IDInfo(PlayerTypes(owner),id));
    if (!u || s.get<int(*)(const CvUnit*)>("_ZNK6CvUnit19getGroupDefinitionsEv")(u) <= 0)
        throw std::runtime_error("unit portrait source has retired or has no art group");
    const auto &player = s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(owner));
    const auto era = s.get<EraTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer13getCurrentEraEv")(&player);
    const auto *art = s.get<const CvArtInfoUnit*(*)(const CvUnit*,int,EraTypes)>("_ZNK6CvUnit10getArtInfoEi8EraTypes")(u,0,era);
    const auto unit = s.get<UnitTypes(*)(const CvUnit*)>("_ZNK6CvUnit11getUnitTypeEv")(u);
    const auto domain = s.get<DomainTypes(*)(const CvUnit*)>("_ZNK6CvUnit13getDomainTypeEv")(u);
    if (!art) throw std::runtime_error("unit portrait art unavailable");
    return {const_cast<CvArtInfoUnit*>(art), era, unit, domain};
}

extern "C" int x5_live_unit_portrait_source_v1(void *mod, void *base, int32_t owner, int32_t id,
    x5_live_unit_portrait_source *out, x5_failure *error) {
    return x5world::run(mod, base, error, [&](const x5world::Session &s) {
        *out = livePortraitSource(s, owner, id);
    });
}

extern "C" int x5_unit_portrait_v1(void *mod, void *base, int kind, int32_t owner, int32_t id, x5_unit_portrait *out, x5_failure *error) {
    return x5world::run(mod,base,error,[&](const x5world::Session &s){
        const CvArtInfoUnit *art=nullptr;
        DomainTypes domain=NO_DOMAIN;
        if(kind==X5_PORTRAIT_LIVE_UNIT){
            const auto source = livePortraitSource(s, owner, id);
            art = static_cast<const CvArtInfoUnit*>(source.art);
            out->unit = source.unit;
            out->era = source.era;
            domain = DomainTypes(source.domain);
        }else if(kind==X5_PORTRAIT_UNIT_TYPE){
            int slots=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
            if(!rosterReady(s))throw std::runtime_error("SDK player roster is not initialized");
            auto player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes");
            auto currentEra=s.get<EraTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer13getCurrentEraEv");
            auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);

            const auto *info=s.infos<CvUnitInfo>("_ZN9CvGlobals11getUnitInfoEv").at(id);
            if(!info || s.get<int(*)(const CvUnitInfo*)>("_ZNK10CvUnitInfo19getGroupDefinitionsEv")(info)<=0)
                throw std::runtime_error("unit type has no art group");
            if(owner<0||owner>=slots)throw std::runtime_error("preview player outside SDK slots");
            const auto &actor=player(PlayerTypes(owner));
            art=s.get<const CvArtInfoUnit*(*)(const CvPlayer*,UnitTypes,int)>("_ZNK8CvPlayer14getUnitArtInfoE9UnitTypesi")(&actor,UnitTypes(id),0);
            domain=s.get<DomainTypes(*)(const CvGame*,UnitTypes)>("_ZNK6CvGame13getUnitDomainE9UnitTypes")(&game,UnitTypes(id));
            out->unit=id;
            out->era=currentEra(&actor);
        }else throw std::runtime_error("unknown unit portrait source");
        if(!art)throw std::runtime_error("unit portrait art unavailable");

        out->land=s.get<bool(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit12getActAsLandEv")(art);
        out->air=s.get<bool(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit11getActAsAirEv")(art);
        out->sea=domain==DOMAIN_SEA;out->domain_air=domain==DOMAIN_AIR;
        out->domain_land=domain==DOMAIN_LAND || domain==DOMAIN_IMMOBILE || domain==NO_DOMAIN;
        out->scale=s.get<float(*)(const CvScalableInfo*)>("_ZNK14CvScalableInfo8getScaleEv")(art);
        out->interface_scale=s.get<float(*)(const CvScalableInfo*)>("_ZNK14CvScalableInfo17getInterfaceScaleEv")(art);
        out->nif=s.get<const char*(*)(const CvArtInfoAsset*)>("_ZNK14CvArtInfoAsset6getNIFEv")(art);
        out->shader=s.get<const char*(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit12getShaderNIFEv")(art);
        out->kfm=s.get<const char*(*)(const CvArtInfoAsset*)>("_ZNK14CvArtInfoAsset6getKFMEv")(art);
    });
}

extern "C" int x5_building_portrait_v1(void *mod, void *base, int32_t id, int background, x5_building_portrait *out, x5_failure *error) {
    return x5world::run(mod, base, error, [&](const x5world::Session &s) {
        const auto count = s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals19getNumBuildingInfosEv")(s.gc);
        if (id < 0 || id >= count) throw std::runtime_error("building type outside active SDK catalog");
        const auto &game = s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        const auto type = BuildingTypes(id);
        const auto *art = s.get<const CvArtInfoBuilding*(*)(const CvGame*,BuildingTypes)>("_ZNK6CvGame18getBuildingArtInfoE13BuildingTypes")(&game,type);
        if (!art) throw std::runtime_error("building preview art unavailable");
        out->water = background && s.get<bool(*)(const CvGame*,BuildingTypes)>("_ZNK6CvGame15isWaterBuildingE13BuildingTypes")(&game,type);
        out->nif = s.get<const char*(*)(const CvArtInfoAsset*)>("_ZNK14CvArtInfoAsset6getNIFEv")(art);
        out->kfm = s.get<const char*(*)(const CvArtInfoAsset*)>("_ZNK14CvArtInfoAsset6getKFMEv")(art);
        out->lsystem = s.get<const char*(*)(const CvArtInfoBuilding*)>("_ZNK17CvArtInfoBuilding14getLSystemNameEv")(art);
        out->scale = s.get<float(*)(const CvScalableInfo*)>("_ZNK14CvScalableInfo8getScaleEv")(art);
        out->interface_scale = s.get<float(*)(const CvScalableInfo*)>("_ZNK14CvScalableInfo17getInterfaceScaleEv")(art);
    });
}

extern "C" int x5_info_portrait_v1(void *mod, void *base, int kind, int32_t id, x5_info_portrait *out, x5_failure *error) {
    return x5world::run(mod, base, error, [&](const x5world::Session &s) {
        const auto &game = s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        const CvArtInfoScalableAsset *art = nullptr;
        if (kind == X5_INFO_BONUS) {
            const auto count = s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals16getNumBonusInfosEv")(s.gc);
            if (id < 0 || id >= count) throw std::runtime_error("bonus type outside active SDK catalog");
            out->show = s.get<CivilopediaWidgetShowTypes(*)(const CvGame*,BonusTypes)>("_ZNK6CvGame13getWidgetShowE10BonusTypes")(&game,BonusTypes(id));
            if (out->show == CIVILOPEDIA_WIDGET_SHOW_NONE) return;
            if (out->show != CIVILOPEDIA_WIDGET_SHOW_LAND && out->show != CIVILOPEDIA_WIDGET_SHOW_WATER)
                throw std::runtime_error("unknown bonus Civilopedia visibility");
            const auto *info = s.infos<CvBonusInfo>("_ZN9CvGlobals12getBonusInfoEv").at(id);
            if (!info) throw std::runtime_error("empty bonus info");
            art = s.get<const CvArtInfoBonus*(*)(const CvBonusInfo*)>("_ZNK11CvBonusInfo10getArtInfoEv")(info);
        } else if (kind == X5_INFO_IMPROVEMENT) {
            const auto count = s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals22getNumImprovementInfosEv")(s.gc);
            if (id < 0 || id >= count) throw std::runtime_error("improvement type outside active SDK catalog");
            out->show = s.get<CivilopediaWidgetShowTypes(*)(const CvGame*,ImprovementTypes)>("_ZNK6CvGame13getWidgetShowE16ImprovementTypes")(&game,ImprovementTypes(id));
            if (out->show == CIVILOPEDIA_WIDGET_SHOW_NONE) return;
            if (out->show != CIVILOPEDIA_WIDGET_SHOW_LAND && out->show != CIVILOPEDIA_WIDGET_SHOW_WATER)
                throw std::runtime_error("unknown improvement Civilopedia visibility");
            const auto *info = s.infos<CvImprovementInfo>("_ZN9CvGlobals18getImprovementInfoEv").at(id);
            if (!info) throw std::runtime_error("empty improvement info");
            art = s.get<const CvArtInfoImprovement*(*)(const CvImprovementInfo*)>("_ZNK17CvImprovementInfo10getArtInfoEv")(info);
        } else throw std::runtime_error("unknown Civilopedia info catalog");
        if (!art) throw std::runtime_error("Civilopedia info art unavailable");

        const CvArtInfoAsset *asset = art;
        const CvScalableInfo *scalable = art;
        out->nif = s.get<const char*(*)(const CvArtInfoAsset*)>("_ZNK14CvArtInfoAsset6getNIFEv")(asset);
        out->kfm = s.get<const char*(*)(const CvArtInfoAsset*)>("_ZNK14CvArtInfoAsset6getKFMEv")(asset);
        out->scale = s.get<float(*)(const CvScalableInfo*)>("_ZNK14CvScalableInfo8getScaleEv")(scalable);
        out->interface_scale = s.get<float(*)(const CvScalableInfo*)>("_ZNK14CvScalableInfo17getInterfaceScaleEv")(scalable);
    });
}
