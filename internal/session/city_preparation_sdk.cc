//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "city_preparation_sdk.h"
#include "CvCity.h"
#include "CvInfos.h"
#include <list>
#include <memory>



extern "C" int x5_city_visible_buildings_v1(void* module, void* base, uintptr_t address,
                                           x5_city_visible_buildings* out, x5_failure* error) {
    return x5world::run(module, base, error, [&](const x5world::Session& s) {
        auto* city = reinterpret_cast<CvCity*>(address);
        if (!city || !out) throw std::runtime_error("City visible buildings lacks its SDK receiver");
        using Buildings = std::list<BuildingTypes>;
        Buildings selected;
        int generics = 0;
        s.get<void(*)(CvCity*, Buildings&, int&)>("_ZN6CvCity19getVisibleBuildingsERNSt7__cxx114listI13BuildingTypesSaIS2_EEERi")(city, selected, generics);
        auto rows = std::make_unique<std::vector<int32_t>>();
        rows->reserve(selected.size());
        for (auto id : selected) rows->push_back(int32_t(id));
        *out = {rows.get(), rows->data(), rows->size(), int32_t(generics)};
        rows.release();
    });
}
extern "C" void x5_city_visible_buildings_drop(void* owner) {
    delete static_cast<std::vector<int32_t>*>(owner);
}
extern "C" int x5_city_building_label_v1(void* module, void* base, uintptr_t address,
                                        int32_t id, const char** out, x5_failure* error) {
    return x5world::run(module, base, error, [&](const x5world::Session& s) {
        const auto* city = reinterpret_cast<const CvCity*>(address);
        if (!city || !out) throw std::runtime_error("City building label lacks its SDK receiver");
        const auto* art = s.get<const CvArtInfoBuilding*(*)(const CvCity*, BuildingTypes)>("_ZNK6CvCity18getBuildingArtInfoE13BuildingTypes")(city, BuildingTypes(id));
        if (!art) throw std::runtime_error("City building label reached NULL art");
        *out = s.get<const char*(*)(const CvArtInfoBuilding*)>("_ZNK17CvArtInfoBuilding14getLSystemNameEv")(art);
        if (!*out) throw std::runtime_error("City building label is NULL");
    });
}
extern "C" int x5_city_coordinate_v1(void* module, void* base, uintptr_t address,
                                    uint8_t axis, int32_t* out, x5_failure* error) {
    return x5world::run(module, base, error, [&](const x5world::Session& s) {
        const auto* city = reinterpret_cast<const CvCity*>(address);
        if (!city || !out) throw std::runtime_error("City coordinate lacks its SDK receiver");
        if (axis == 0) *out = s.get<int(*)(const CvCity*)>("_ZNK6CvCity4getYEv")(city);
        else if (axis == 1) *out = s.get<int(*)(const CvCity*)>("_ZNK6CvCity4getXEv")(city);
        else throw std::runtime_error("Unknown City coordinate getter");
    });
}
