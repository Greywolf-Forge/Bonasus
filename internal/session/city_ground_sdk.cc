//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "city_ground_sdk.h"
#include "CvCity.h"
#include "CvPlot.h"
#include "CvPlayerAI.h"
#include <cwchar>



extern "C" int x5_city_plot_point_v1(void* module, void* base, uintptr_t address,
                                     float* x, float* y, x5_failure* error) {
    return x5world::run(module, base, error, [&](const x5world::Session& s) {
        const auto* city = reinterpret_cast<const CvCity*>(address);
        if (!city || !x || !y) throw std::runtime_error("City plot point lacks its actual receiver");
        auto plot = s.get<CvPlot*(*)(const CvCity*)>("_ZNK6CvCity4plotEv");
        const auto* plotY = plot(city);
        if (!plotY) throw std::runtime_error("City plot Y receiver is NULL");
        *y = s.get<float(*)(const CvPlot*)>("_ZNK6CvPlot9getPointYEv")(plotY);
        const auto* plotX = plot(city);
        if (!plotX) throw std::runtime_error("City plot X receiver is NULL");
        *x = s.get<float(*)(const CvPlot*)>("_ZNK6CvPlot9getPointXEv")(plotX);
    });
}


extern "C" int x5_city_attribute_ordinal_v1(void* module, void* base, uintptr_t address,
                                            int32_t kind, int32_t* out, x5_failure* error) {
    return x5world::run(module, base, error, [&](const x5world::Session& s) {
        const auto* city = reinterpret_cast<const CvCity*>(address);
        if (!city || !out) throw std::runtime_error("City attribute lacks its actual receiver");
        if (kind == X5_CITY_ATTRIBUTE_ERA) {
            const auto owner = s.get<PlayerTypes(*)(const CvCity*)>("_ZNK6CvCity8getOwnerEv")(city);
            auto& player = s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(owner);
            *out = int32_t(s.get<EraTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer13getCurrentEraEv")(&player));
        } else if (kind == X5_CITY_ATTRIBUTE_STYLE) {
            *out = int32_t(s.get<ArtStyleTypes(*)(const CvCity*)>("_ZNK6CvCity15getArtStyleTypeEv")(city));
        } else {
            throw std::runtime_error("Unknown City attribute reader");
        }
    });
}

extern "C" int x5_city_name_key_v1(void* module, void* base, uintptr_t address,
                                   const x5_wide** text, size_t* length, x5_failure* error) {
    return x5world::run(module, base, error, [&](const x5world::Session& s) {
        const auto* city = reinterpret_cast<const CvCity*>(address);
        if (!city || !text || !length) throw std::runtime_error("City name key lacks its actual receiver");
        const auto* value = s.get<const wchar_t*(*)(const CvCity*)>("_ZNK6CvCity10getNameKeyEv")(city);
        if (!value) throw std::runtime_error("City name key is NULL");
        *text = reinterpret_cast<const x5_wide*>(value);
        *length = std::wcslen(value);
    });
}

extern "C" int x5_city_plot_axis_v1(void* module, void* base, uintptr_t address,
                                    int32_t axis, float* value, x5_failure* error) {
    return x5world::run(module, base, error, [&](const x5world::Session& s) {
        const auto* city = reinterpret_cast<const CvCity*>(address);
        if (!city || !value || (axis != X5_CITY_PLOT_X && axis != X5_CITY_PLOT_Y))
            throw std::runtime_error("City plot axis lacks its actual receiver/selector");
        const auto* plot = s.get<CvPlot*(*)(const CvCity*)>("_ZNK6CvCity4plotEv")(city);
        if (!plot) throw std::runtime_error("City plot axis receiver is NULL");
        *value = axis == X5_CITY_PLOT_Y
            ? s.get<float(*)(const CvPlot*)>("_ZNK6CvPlot9getPointYEv")(plot)
            : s.get<float(*)(const CvPlot*)>("_ZNK6CvPlot9getPointXEv")(plot);
    });
}
