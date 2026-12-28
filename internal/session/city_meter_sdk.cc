//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "world_bridge.hpp"
#include "city_meter_sdk.h"
#include "CvCity.h"
#include "CvGameTextMgr.h"
#include <cstring>
#include <new>

namespace {
using CityMeterColors = std::vector<NiColorA>;
static_assert(sizeof(NiColorA) == 4*sizeof(float));
static_assert(sizeof(x5_bar_color) == sizeof(NiColorA));
}



extern "C" int x5_city_meter_count_v1(void* module, void* base,
                                      int32_t* out, x5_failure* failure) {
    return x5world::run(module, base, failure, [&](const x5world::Session& s) {
        if (!out) throw std::runtime_error("City meter count lacks output");
        *out = s.get<int(*)(const CvGlobals*)>("_ZNK9CvGlobals20getNUM_INFOBAR_TYPESEv")(s.gc);
    });
}

extern "C" void* x5_city_meter_colors_new_v1(void) {
    return new(std::nothrow) CityMeterColors();
}
extern "C" void x5_city_meter_colors_drop_v1(void* value) {
    delete static_cast<CityMeterColors*>(value);
}

extern "C" int x5_city_meter_colors_fill_v1(void* module, void* base,
                                           uintptr_t address, int32_t kind, void* value,
                                           x5_failure* failure) {
    return x5world::run(module, base, failure, [&](const x5world::Session& s) {
        auto* city = reinterpret_cast<CvCity*>(address);
        auto* rows = static_cast<CityMeterColors*>(value);
        if (!city || !rows || (kind != X5_CITY_METER_FOOD && kind != X5_CITY_METER_PRODUCTION))
            throw std::runtime_error("City meter colors lack actual receiver/vector/selector");
        auto& manager = s.get<CvGameTextMgr&(*)()>("_ZN13CvGameTextMgr11GetInstanceEv")();
        using Colors = void(*)(CvGameTextMgr*, CvCity*, CityMeterColors&);
        const char* symbol = kind == X5_CITY_METER_FOOD
            ? "_ZN13CvGameTextMgr29getCityBillboardFoodbarColorsEP6CvCityRSt6vectorI8NiColorASaIS3_EE"
            : "_ZN13CvGameTextMgr35getCityBillboardProductionbarColorsEP6CvCityRSt6vectorI8NiColorASaIS3_EE";
        s.get<Colors>(symbol)(&manager, city, *rows);
    });
}



extern "C" int x5_city_meter_color_at_v1(void* value, size_t index,
                                        int32_t* present, x5_bar_color* out) {
    const auto* rows = static_cast<const CityMeterColors*>(value);
    if (!rows || !present || !out) return 0;
    *present = index < rows->size();
    if (*present) std::memcpy(out, &(*rows)[index], sizeof(*out));
    return 1;
}
