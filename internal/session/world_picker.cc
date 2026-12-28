//go:build bts319 && linux && amd64 && cgo

#include "world_picker.h"
#include "world_bridge.hpp"

using namespace x5world;
namespace {
int count(const Session &s) {
    return s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals22getNumWorldPickerInfosEv")(s.gc);
}
CvWorldPickerInfo *row(const Session &s, int32_t index) {
    if (index < 0 || index >= count(s)) throw std::out_of_range("WorldPickerInfo");
    return &s.get<CvWorldPickerInfo &(*)(CvGlobals *, int)>("_ZN9CvGlobals18getWorldPickerInfoEi")(s.gc,index);
}
using Length = int (*)(CvWorldPickerInfo *);
using Path = const char *(*)(CvWorldPickerInfo *, int);
constexpr auto climates = "_ZN17CvWorldPickerInfo14getNumClimatesEv";
constexpr auto decals = "_ZN17CvWorldPickerInfo22getNumWaterLevelDecalsEv";
constexpr auto gloss = "_ZN17CvWorldPickerInfo21getNumWaterLevelGlossEv";
constexpr auto sizes = "_ZN17CvWorldPickerInfo11getNumSizesEv";
}
extern "C" int x5_picker_count_v1(void *mod, void *base, int32_t *out, x5_failure *err) {
    return run(mod,base,err,[&](const Session &s) { *out = count(s); });
}
extern "C" int x5_picker_row_v1(void *mod, void *base, int32_t index, x5_picker_info_v1 *out, x5_failure *err) {
    return run(mod,base,err,[&](const Session &s) {
        auto r = row(s,index);
        using Text = const char *(*)(CvWorldPickerInfo *);
        out->map = s.get<Text>("_ZN17CvWorldPickerInfo10getMapNameEv")(r);
        out->model = s.get<Text>("_ZN17CvWorldPickerInfo12getModelFileEv")(r);
        out->climates = s.get<Length>(climates)(r);
        out->decals = s.get<Length>(decals)(r);
        out->gloss = s.get<Length>(gloss)(r);
        out->sizes = s.get<Length>(sizes)(r);
    });
}
extern "C" int x5_picker_selection_v1(void *mod, void *base, int32_t index, int32_t climate,
                                      int32_t water, int32_t size, x5_picker_assets_v1 *out, x5_failure *err) {
    return run(mod,base,err,[&](const Session &s) {
        auto r = row(s,index);
        if (climate < 0 || climate >= s.get<Length>(climates)(r) ||
            water < 0 || water >= s.get<Length>(decals)(r) || water >= s.get<Length>(gloss)(r) ||
            size < 0 || size >= s.get<Length>(sizes)(r)) throw std::out_of_range("WorldPickerInfo member");
        out->climate = s.get<Path>("_ZN17CvWorldPickerInfo14getClimatePathEi")(r,climate);
        out->decal = s.get<Path>("_ZN17CvWorldPickerInfo22getWaterLevelDecalPathEi")(r,water);
        out->gloss = s.get<Path>("_ZN17CvWorldPickerInfo22getWaterLevelGlossPathEi")(r,water);
        out->scale = s.get<float (*)(CvWorldPickerInfo *, int)>("_ZN17CvWorldPickerInfo7getSizeEi")(r,size);
    });
}
