//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "city_layout.h"
#include "CvCity.h"
#include "CvPlayerAI.h"
#include "CvInfos.h"
#include "CvGameAI.h"
#include <cwchar>
#include <cmath>
#include <list>
#include <memory>



extern "C" int x5_city_wall_v1(void* mod, void* base, uintptr_t address,
                                x5_city_wall* out, x5_failure* error) {
    return x5world::run(mod,base,error,[&](const x5world::Session& s) {
        const auto* city=reinterpret_cast<const CvCity*>(address);
        if (!city || !out) throw std::runtime_error("invalid City wall request");
        auto& game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        const auto active=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        if (active<0 || active>=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc))
            throw std::runtime_error("City wall has no active player");
        auto& viewer=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(active);
        const auto era=s.get<EraTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer13getCurrentEraEv")(&viewer);
        const auto* info=s.infos<CvEraInfo>("_ZN9CvGlobals10getEraInfoEv").at(era);
        if (!info) throw std::runtime_error("City wall viewer era unavailable");
        const auto* name=s.get<const char*(*)(const CvInfoBase*)>("_ZNK10CvInfoBase7getTypeEv")(info);
        if (!name || !*name) throw std::runtime_error("City wall viewer era has no type");
        const bool supplied=s.get<bool(*)(const CvCity*)>("_ZNK6CvCity14isWallOverrideEv")(city);
        *out={name,nullptr,0,supplied};
        if (!supplied) return;
        using Points=std::vector<std::pair<float,float>>;
        const auto& points=s.get<const Points&(*)(const CvCity*)>("_ZNK6CvCity21getWallOverridePointsEv")(city);
        auto copy=std::make_unique<x5_wall_xy[]>(points.size());
        for (size_t i=0;i<points.size();++i) {
            const auto& p=points[i];
            if (!std::isfinite(p.first) || !std::isfinite(p.second))
                throw std::runtime_error("nonfinite SDK wall point");
            copy[i]={p.first,p.second};
        }
        out->count=points.size();
        out->points=copy.release();
    });
}

extern "C" void x5_city_wall_drop(x5_wall_xy* points) { delete[] points; }

extern "C" int x5_city_layout_plot_v1(void *mod, void *base, uintptr_t address,
                                        uintptr_t *out, x5_failure *error) {
    return x5world::run(mod,base,error,[&](const x5world::Session &s){
        auto *city=reinterpret_cast<const CvCity*>(address);
        if (!city || !out) throw std::runtime_error("City layout lacks its plot receiver");
        auto *plot=s.get<CvPlot*(*)(const CvCity*)>("_ZNK6CvCity4plotEv")(city);
        if (!plot) throw std::runtime_error("City layout plot is unavailable");
        *out=reinterpret_cast<uintptr_t>(plot);
    });
}

extern "C" int x5_city_objects_v1(void *mod, void *base, uintptr_t address,
                                   x5_city_objects *out, x5_failure *error) {
    return x5world::run(mod,base,error,[&](const x5world::Session &s){
        auto *city=reinterpret_cast<CvCity*>(address);
        if (!city) throw std::runtime_error("CITY_ROOT requires a live SDK city");
        auto owner=s.get<PlayerTypes(*)(const CvCity*)>("_ZNK6CvCity8getOwnerEv")(city);
        auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(owner);
        const auto era=s.get<EraTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer13getCurrentEraEv")(&player);
        const auto style=s.get<ArtStyleTypes(*)(const CvCity*)>("_ZNK6CvCity15getArtStyleTypeEv")(city);
        const auto *name=s.get<const wchar_t*(*)(const CvCity*)>("_ZNK6CvCity10getNameKeyEv")(city);
        if (!name) throw std::runtime_error("CITY_ROOT city name key is null");

        using Buildings=std::list<BuildingTypes>;
        Buildings selected;
        int generics=0;
        s.get<void(*)(CvCity*,Buildings&,int&)>("_ZN6CvCity19getVisibleBuildingsERNSt7__cxx114listI13BuildingTypesSaIS2_EEERi")(city,selected,generics);
        auto art=s.get<const CvArtInfoBuilding*(*)(const CvCity*,BuildingTypes)>("_ZNK6CvCity18getBuildingArtInfoE13BuildingTypes");
        auto label=s.get<const char*(*)(const CvArtInfoBuilding*)>("_ZNK17CvArtInfoBuilding14getLSystemNameEv");
        auto rows=std::make_unique<std::vector<x5_city_building>>();
        rows->reserve(selected.size());
        for (auto type:selected) {
            const auto *model=art(city,type);
            if (!model) throw std::runtime_error("CITY_ROOT building art unavailable");
            rows->push_back({int32_t(type),label(model)});
        }
        *out={rows.get(),rows->data(),rows->size(),reinterpret_cast<const x5_wide*>(name),
              std::wcslen(name),generics,int32_t(era),int32_t(style)};
        rows.release();
    });
}

extern "C" int x5_city_visibility_priority_v1(void *mod,void *base,uintptr_t city,
                                       int32_t building,float *out,x5_failure *error) {
    return x5world::run(mod,base,error,[&](const x5world::Session &s){
        *out=s.get<float(*)(const CvCity*,BuildingTypes)>("_ZNK6CvCity29getBuildingVisibilityPriorityE13BuildingTypes")(reinterpret_cast<const CvCity*>(city),BuildingTypes(building));
    });
}

extern "C" void x5_city_objects_drop(void *p) {
    delete static_cast<std::vector<x5_city_building>*>(p);
}

extern "C" int x5_city_building_model_v1(void *module, void *base, uintptr_t address,
                                         int32_t id, x5_city_art *out, x5_failure *error) {
    return x5world::run(module,base,error,[&](const x5world::Session &s) {
        auto *city=reinterpret_cast<const CvCity*>(address);
        const auto *art=s.get<const CvArtInfoBuilding*(*)(const CvCity*,BuildingTypes)>(
          "_ZNK6CvCity18getBuildingArtInfoE13BuildingTypes")(city,BuildingTypes(id));
        if (!art) throw std::runtime_error("CITY_ROOT building model unavailable");
        out->nif=s.get<const char*(*)(const CvArtInfoAsset*)>("_ZNK14CvArtInfoAsset6getNIFEv")(art);
        out->kfm=s.get<const char*(*)(const CvArtInfoAsset*)>("_ZNK14CvArtInfoAsset6getKFMEv")(art);
        out->scale=s.get<float(*)(const CvScalableInfo*)>("_ZNK14CvScalableInfo8getScaleEv")(art);
        out->animated=s.get<bool(*)(const CvArtInfoBuilding*)>("_ZNK17CvArtInfoBuilding10isAnimatedEv")(art);
    });
}

extern "C" int x5_dirty_cities_v1(void *module,void *base,x5_dirty_cities *out,x5_failure *error) {
    return x5world::run(module,base,error,[&](const x5world::Session &s){
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        const auto team=s.get<TeamTypes(*)(const CvGame*)>("_ZNK6CvGame13getActiveTeamEv")(&game);
        std::vector<uintptr_t> rows;
        if(team!=NO_TEAM){
            auto count=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
            auto player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes");
            auto alive=s.get<bool(*)(const CvPlayer*)>("_ZNK8CvPlayer7isAliveEv");
            auto first=s.get<CvCity*(*)(const CvPlayer*,int*,bool)>("_ZNK8CvPlayer9firstCityEPib");
            auto next=s.get<CvCity*(*)(const CvPlayer*,int*,bool)>("_ZNK8CvPlayer8nextCityEPib");
            auto reveals=s.get<bool(*)(const CvCity*,TeamTypes,bool)>("_ZNK6CvCity10isRevealedE9TeamTypesb");
            auto dirty=s.get<bool(*)(const CvCity*)>("_ZNK6CvCity13isLayoutDirtyEv");
            for(int id=0;id<count;++id) {
                auto &p=player(PlayerTypes(id));if(!alive(&p))continue;
                int it=0;
                for(auto *c=first(&p,&it,false);c;c=next(&p,&it,false)) {
                    if(reveals(c,team,true)&&dirty(c)) rows.push_back(reinterpret_cast<uintptr_t>(c));
                }
            }
        }
        if (rows.empty()) { *out={}; return; }
        auto owner=std::make_unique<std::vector<uintptr_t>>(std::move(rows));
        *out={owner.get(),owner->data(),owner->size()};owner.release();
    });
}
extern "C" void x5_dirty_cities_drop(void *owner) {delete static_cast<std::vector<uintptr_t>*>(owner);}
extern "C" int x5_city_layout_finish_v1(void *module,void *base,uintptr_t city,x5_failure *error) {
    return x5world::run(module,base,error,[&](const x5world::Session &s){
        s.get<void(*)(CvCity*,bool)>("_ZN6CvCity14setLayoutDirtyEb")(reinterpret_cast<CvCity*>(city),false);
    });
}
