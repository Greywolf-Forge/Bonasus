//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "city_selection.h"
#include "CvCity.h"
#include "CvGameAI.h"
#include "CvPlayerAI.h"

namespace {
struct CitySlots {
    std::vector<CvWString> names;
    std::vector<x5_named_city> items;
};
}
extern "C" void x5_numeric_city_slots_drop(void *owned) { delete static_cast<CitySlots*>(owned); }



extern "C" int x5_numeric_city_slots_v1(void *mod,void *base,void **owned,const x5_named_city **items,size_t *size,x5_failure *err) {
    return x5world::run(mod,base,err,[&](const x5world::Session &s) {
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto active=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        if(active==NO_PLAYER)return;
        auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(active);
        const int count=s.get<int(*)(const CvPlayer*)>("_ZNK8CvPlayer12getNumCitiesEv")(&player);
        auto get=s.get<CvCity*(*)(const CvPlayer*,int)>("_ZNK8CvPlayer7getCityEi");
        auto name=s.get<const CvWString(*)(const CvCity*,unsigned)>("_ZNK6CvCity7getNameEj");
        auto id=s.get<IDInfo(*)(const CvCity*)>("_ZNK6CvCity9getIDInfoEv");
        auto storage=std::make_unique<CitySlots>();
        storage->names.reserve(count);
        storage->items.reserve(count);
        for(int i=0;i<count;++i){
            auto *city=get(&player,i);
            if(!city)continue;
            const auto ref=id(city);
            const auto &text=storage->names.emplace_back(name(city,0));
            storage->items.push_back({{ref.eOwner,ref.iID,city},reinterpret_cast<const x5_wide*>(text.c_str()),text.size()});
        }
        *items=storage->items.data();
        *size=storage->items.size();
        *owned=storage.release();
    });
}
