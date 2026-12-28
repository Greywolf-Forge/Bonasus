//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "formation.h"
#include "CvCity.h"
#include "CvMap.h"
#include "CvDLLUtilityIFaceBase.h"
#include "CvDLLInterfaceIFaceBase.h"
#include "CvPlot.h"
#include "CvRandom.h"
#include "CvSelectionGroup.h"
#include "CvUnit.h"
#include <algorithm>
#include <memory>

namespace {
struct FormCatalog {
  std::vector<x5_form_row> rows;
  std::vector<std::vector<x5_form_entry>> entries;
};
x5_placement placement(const x5world::Session &s, CvUnit *u,
                       const CvPlot *plot) {
  auto pt = s.get<NiPoint3 (*)(const CvPlot *)>("_ZNK6CvPlot8getPointEv")(plot);
  auto *dll = s.get<CvDLLUtilityIFaceBase *(*)(CvGlobals *)>(
      "_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
  auto *selection = dll->getInterfaceIFace()->getSelectionList();
  if (!selection)
    throw std::runtime_error(
        "interface did not supply its SDK selection group");
  auto angle =
      s.get<float (*)(DirectionTypes)>("_Z14directionAngle14DirectionTypes");
  auto facing = s.get<DirectionTypes (*)(const CvUnit *, bool)>(
      "_ZNK6CvUnit18getFacingDirectionEb")(u, false);
  int limit = s.get<int (*)(CvGlobals *)>(
      "_ZN9CvGlobals23getUNIT_MULTISELECT_MAXEv")(s.gc);
  auto index = s.get<int (*)(const CvSelectionGroup *, CvUnit *, int)>(
      "_ZNK16CvSelectionGroup12getUnitIndexEP6CvUniti");
  auto group =
      s.get<CvSelectionGroup *(*)(const CvUnit *)>("_ZNK6CvUnit8getGroupEv")(u);
  const auto xy = s.plots();
  return {xy.x(plot),
          xy.y(plot),
          index(selection, u, limit),
          s.get<int (*)(const CvSelectionGroup *)>(
              "_ZNK16CvSelectionGroup11getNumUnitsEv")(selection),
          limit,
          group ? index(group, u, limit) : -1,
          pt.x,
          pt.y,
          pt.z,
          s.get<float (*)(CvGlobals *)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc),
          angle(DIRECTION_SOUTH),
          angle(facing),
          s.get<float (*)(CvGlobals *)>(
              "_ZN9CvGlobals28getUNIT_MULTISELECT_DISTANCEEv")(s.gc)};
}
}
extern "C" int x5_form_catalog_v1(void *mod, void *base, x5_form_catalog *out,
                                  x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto &forms =
        s.infos<CvUnitFormationInfo>("_ZN9CvGlobals20getUnitFormationInfoEv");
    auto getType = s.get<const char *(*)(const CvUnitFormationInfo *)>(
        "_ZNK19CvUnitFormationInfo16getFormationTypeEv");
    auto getEvents = s.get<
        const std::vector<EntityEventTypes> &(*)(const CvUnitFormationInfo *)>(
        "_ZNK19CvUnitFormationInfo13getEventTypesEv");
    auto getCount = s.get<int (*)(const CvUnitFormationInfo *)>(
        "_ZNK19CvUnitFormationInfo17getNumUnitEntriesEv");
    auto getEntry =
        s.get<const CvUnitEntry &(*)(const CvUnitFormationInfo *, int)>(
            "_ZNK19CvUnitFormationInfo12getUnitEntryEi");
    auto data = std::make_unique<FormCatalog>();
    data->entries.resize(forms.size());
    data->rows.reserve(forms.size());
    for (size_t i = 0; i < forms.size(); ++i) {
      auto *f = forms[i];
      if (!f)
        throw std::runtime_error("null SDK formation");
      const auto &events = getEvents(f);
      auto &entries = data->entries[i];
      int count = getCount(f);
      if (count < 0)
        throw std::runtime_error("negative formation entry count");
      entries.reserve(count);
      for (int j = 0; j < count; ++j) {
        const auto &e = getEntry(f, j);
        entries.push_back({e.m_position.x, e.m_position.y, e.m_fRadius,
                           e.m_fFacingDirection, e.m_fFacingVariance});
      }
      static_assert(sizeof(EntityEventTypes) == sizeof(int));
      data->rows.push_back({getType(f),
                            reinterpret_cast<const int *>(events.data()),
                            events.size(), entries.data(), entries.size()});
    }
    *out = {data.get(), data->rows.data(), data->rows.size()};
    data.release();
  });
}
extern "C" void x5_form_catalog_drop(void *p) {
  delete static_cast<FormCatalog *>(p);
}
extern "C" int x5_unit_layout_v1(void *mod, void *base, uintptr_t addr,
                                 x5_unit_layout *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto *u = reinterpret_cast<CvUnit *>(addr);
    auto *plot = s.get<CvPlot *(*)(const CvUnit *)>("_ZNK6CvUnit4plotEv")(u);
    if (!plot)
      throw std::runtime_error("unit setup without original SDK plot");
    auto *dll = s.get<CvDLLUtilityIFaceBase *(*)(CvGlobals *)>(
        "_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
    auto *data = new std::vector<int>();
    std::unique_ptr<std::vector<int>> storage(data);
    int groups =
        s.get<int (*)(const CvUnit *)>("_ZNK6CvUnit19getGroupDefinitionsEv")(u);
    if (groups < 0)
      throw std::runtime_error("negative SDK mesh group count");
    auto required = s.get<int (*)(const CvUnit *, int)>(
        "_ZNK6CvUnit20getUnitGroupRequiredEi");
    for (int i = 0; i < groups; ++i)
      data->push_back(required(u, i));
    auto &mission = s.get<CvMissionInfo &(*)(CvGlobals *, MissionTypes)>(
        "_ZN9CvGlobals14getMissionInfoE12MissionTypes")(s.gc, MISSION_IDLE);
    *out = {
        s.get<PlayerTypes (*)(const CvUnit *)>("_ZNK6CvUnit8getOwnerEv")(u),
        s.get<int (*)(const CvUnit *)>("_ZNK6CvUnit5getIDEv")(u),
        s.get<int (*)(const CvUnit *)>("_ZNK6CvUnit16getSubUnitsAliveEv")(u),
        s.get<int (*)(const CvUnit *)>("_ZNK6CvUnit12getGroupSizeEv")(u),
        dll->getGraphicOption(GRAPHICOPTION_SINGLE_UNIT_GRAPHICS),
        s.get<EntityEventTypes (*)(const CvMissionInfo *)>(
            "_ZNK13CvMissionInfo14getEntityEventEv")(&mission),
        placement(s, u, plot),
        s.get<const char *(*)(const CvUnit *)>(
            "_ZNK6CvUnit16getFormationTypeEv")(u),
        data,
        data->data(),
        data->size(),
        -1,
        s.get<int (*)(const CvUnit *)>("_ZNK6CvUnit14getCombatTimerEv")(u),
        s.get<CvUnit *(*)(const CvUnit *)>("_ZNK6CvUnit13getCombatUnitEv")(u) != nullptr};
    out->animation_speed = s.get<float (*)(const CvUnit *)>(
        "_ZNK6CvUnit20getAnimationMaxSpeedEv")(u);


    std::fill_n(out->move_sequences, 3, -1);
    storage.release();
  });
}
extern "C" int x5_unit_place_at(void *mod, void *base, uintptr_t addr, int x,
                                int y, x5_placement *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    auto *plot = s.get<CvPlot *(*)(const CvMap *, int, int)>(
        "_ZNK5CvMap4plotEii")(&map, x, y);
    const auto xy = s.plots();
    if (!plot || xy.x(plot) != x || xy.y(plot) != y)
      throw std::runtime_error("unit movement destination outside its SDK map");
    *out = placement(s, reinterpret_cast<CvUnit *>(addr), plot);
  });
}
extern "C" void x5_unit_layout_drop(void *p) {
  delete static_cast<std::vector<int> *>(p);
}
extern "C" int x5_city_layout_v1(void *mod, void *base, uintptr_t addr,
                                 x5_city_layout *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto *c = reinterpret_cast<CvCity *>(addr);
    auto *plot = s.get<CvPlot *(*)(const CvCity *)>("_ZNK6CvCity4plotEv")(c);
    if (!plot)
      throw std::runtime_error("city setup without an SDK plot");
    auto point =
        s.get<NiPoint3 (*)(const CvPlot *)>("_ZNK6CvPlot8getPointEv")(plot);
    const int missions = s.get<int (*)(const CvGlobals *)>(
        "_ZNK9CvGlobals18getNumMissionInfosEv")(s.gc);
    if (MISSION_FOUND >= missions)
      throw std::runtime_error("city setup outside the current SDK mission catalog");
    auto &found = s.get<CvMissionInfo &(*)(CvGlobals *, MissionTypes)>(
        "_ZN9CvGlobals14getMissionInfoE12MissionTypes")(s.gc, MISSION_FOUND);
    const int found_time = s.get<int (*)(const CvMissionInfo *)>(
        "_ZNK13CvMissionInfo7getTimeEv")(&found);
    const auto xy = s.plots();
    *out = {s.get<PlayerTypes (*)(const CvCity *)>("_ZNK6CvCity8getOwnerEv")(c),
            s.get<int (*)(const CvCity *)>("_ZNK6CvCity5getIDEv")(c),
            xy.x(plot),
            xy.y(plot),
            s.get<ArtStyleTypes (*)(const CvCity *)>(
                "_ZNK6CvCity15getArtStyleTypeEv")(c),
            s.get<CitySizeTypes (*)(const CvCity *)>(
                "_ZNK6CvCity15getCitySizeTypeEv")(c),
            s.get<int (*)(const CvCity *)>("_ZNK6CvCity13getPopulationEv")(c),
            found_time, point.x,
            point.y,
            point.z};
  });
}
extern "C" int x5_layout_draw_v1(void *mod, void *base, float *out,
                                 size_t count, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto &random = s.get<CvRandom &(*)(CvGlobals *)>(
        "_ZN9CvGlobals12getASyncRandEv")(s.gc);
    auto draw = s.get<float (*)(CvRandom *)>("_ZN8CvRandom8getFloatEv");
    for (size_t i = 0; i < count; i++)
      out[i] = draw(&random);
  });
}
