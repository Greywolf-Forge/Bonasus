//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "city_info.h"
#include "graphics_crt.h"
#include "CvArtFileMgr.h"
#include "CvCity.h"
#include "CvDLLUtilityIFaceBase.h"
#include "CvGameAI.h"
#include "CvGameTextMgr.h"

namespace {
struct Meter {
  std::vector<x5_bar_color> palette;
  std::vector<float> values;
  bool shown{};
  x5_city_meter view() const {
    return {palette.data(), palette.size(), values.data(), values.size(),
            shown};
  }
};
struct Storage {
  CvWStringBuffer name, population, order, icons;
  Meter food, production;
};
x5_bar_color color(const NiColorA &v) { return {v.r, v.g, v.b, v.a}; }
x5_city_text text(CvWStringBuffer &buf) {
  auto *v = buf.getCString();
  return {reinterpret_cast<const x5_wide *>(v), std::wcslen(v)};
}
}
extern "C" void x5_city_content_drop(void *v) {
  delete static_cast<Storage *>(v);
}
extern "C" int x5_interface_art_path(void *mod, void *base, const char *type,
                                     const char **out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto &art =
        s.get<CvArtFileMgr &(*)()>("_ZN12CvArtFileMgr11GetInstanceEv")();
    auto *info =
        s.get<CvArtInfoInterface *(*)(const CvArtFileMgr *, const char *)>(
            "_ZNK12CvArtFileMgr19getInterfaceArtInfoEPKc")(&art, type);
    if (!info)
      throw std::runtime_error(type);
    *out = s.get<const char *(*)(const CvAssetInfoBase *)>(
        "_ZNK15CvAssetInfoBase7getPathEv")(info);
  });
}
extern "C" int x5_city_content_read(void *mod, void *base, void *obj,
                                    x5_city_content *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto d = std::make_unique<Storage>();
    auto *city = static_cast<CvCity *>(obj);
    auto &manager =
        s.get<CvGameTextMgr &(*)()>("_ZN13CvGameTextMgr11GetInstanceEv")();
    using Colors = void (*)(CvGameTextMgr *, CvCity *, std::vector<NiColorA> &);
    using Bars = bool (*)(const CvCity *, std::vector<float> &);
    using Text = void (*)(CvGameTextMgr *, CvWStringBuffer &, CvCity *);
    std::vector<NiColorA> palette;
    s.get<Colors>("_ZN13CvGameTextMgr29getCityBillboardFoodbarColorsEP6CvCityRS"
                  "t6vectorI8NiColorASaIS3_EE")(&manager, city, palette);
    for (const auto &v : palette)
      d->food.palette.push_back(color(v));
    s.get<Colors>("_ZN13CvGameTextMgr35getCityBillboardProductionbarColorsEP6Cv"
                  "CityRSt6vectorI8NiColorASaIS3_EE")(&manager, city, palette);
    for (const auto &v : palette)
      d->production.palette.push_back(color(v));
    NiColorA dot, ink;
    s.get<void (*)(const CvCity *, NiColorA &, NiColorA &)>(
        "_ZNK6CvCity30getCityBillboardSizeIconColorsER8NiColorAS1_")(city, dot,
                                                                     ink);
    s.get<Text>("_ZN13CvGameTextMgr32buildCityBillboardCityNameStringER15CvWStr"
                "ingBufferP6CvCity")(&manager, d->name, city);
    s.get<void (*)(CvGameTextMgr *, CvWStringBuffer &, CvCity *,
                   const NiColorA &)>(
        "_ZN13CvGameTextMgr32buildCityBillboardCitySizeStringER15CvWStringBuffe"
        "rP6CvCityRK8NiColorA")(&manager, d->population, city, ink);
    s.get<Text>("_ZN13CvGameTextMgr34buildCityBillboardProductionStringER15CvWS"
                "tringBufferP6CvCity")(&manager, d->order, city);
    s.get<Text>("_ZN13CvGameTextMgr28buildCityBillboardIconStringER15CvWStringB"
                "ufferP6CvCity")(&manager, d->icons, city);
    auto icon = s.get<const char *(*)(const CvCity *)>(
        "_ZNK6CvCity30getCityBillboardProductionIconEv")(city);
    auto capital =
        s.get<bool (*)(const CvCity *)>("_ZNK6CvCity10isStarCityEv")(city);
    std::vector<float> values;
    d->food.shown = s.get<Bars>(
        "_ZNK6CvCity21getFoodBarPercentagesERSt6vectorIfSaIfEE")(city, values);
    d->food.values = values;
    d->production.shown = s.get<Bars>(
        "_ZNK6CvCity27getProductionBarPercentagesERSt6vectorIfSaIfEE")(city,
                                                                       values);
    d->production.values = std::move(values);
    auto background = s.get<NiColorA (*)(const CvCity *)>(
        "_ZNK6CvCity21getBarBackgroundColorEv")(city);
    auto selectable =
        s.get<bool (*)(const CvCity *)>("_ZNK6CvCity13canBeSelectedEv")(city);
    *out = {d.get(),
            d->food.view(),
            d->production.view(),
            color(dot),
            color(ink),
            color(background),
            text(d->name),
            text(d->population),
            text(d->order),
            text(d->icons),
            icon,
            capital,
            selectable};
    d.release();
  });
}

namespace {
struct Groups {
  std::vector<std::vector<wchar_t>> native;
  std::vector<x5_font_group> rows;
};
}
extern "C" void x5_bitmap_font_drop(void *v) {
  delete static_cast<Groups *>(v);
}
extern "C" int x5_bitmap_font_groups(void *mod, void *base,
                                     x5_bitmap_symbols *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto d = std::make_unique<Groups>();
    auto &mgr =
        s.get<CvGameTextMgr &(*)()>("_ZN13CvGameTextMgr11GetInstanceEv")();
    std::vector<int> rows;
    s.get<void (*)(CvGameTextMgr *, std::vector<std::vector<wchar_t>> &,
                   std::vector<int> &)>(
        "_ZN13CvGameTextMgr14getFontSymbolsERSt6vectorIS0_IwSaIwEESaIS2_EERS0_"
        "IiSaIiEE")(&mgr, d->native, rows);
    if (rows.size() != d->native.size())
      throw std::runtime_error(
          "SDK GameFont groups disagree with their row counts");
    for (size_t i = 0; i < rows.size(); ++i) {
      const auto &g = d->native[i];
      d->rows.push_back(
          {reinterpret_cast<const x5_wide *>(g.data()), g.size(), rows[i]});
    }
    *out = {d.get(), d->rows.data(), d->rows.size()};
    d.release();
  });
}

extern "C" int x5_city_effect_value(void *mod, void *base, void *source, int op,
                                    int *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto *city = static_cast<CvCity *>(source);
    using Query = bool (*)(const CvCity *);
    auto team = [&]() {
      return s.get<TeamTypes (*)(const CvCity *)>("_ZNK6CvCity7getTeamEv")(
          city);
    };
    auto game = [&]() -> CvGameAI & {
      return s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    };
    switch (op) {
    case X5_CITY_EFFECTS_OPTION:
      *out = s.get<CvDLLUtilityIFaceBase *(*)(CvGlobals *)>(
                  "_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc)
                 ->getGraphicOption(GRAPHICOPTION_EFFECTS_DISABLED);
      break;
    case X5_CITY_WLTKD:
      *out = s.get<Query>("_ZNK6CvCity18isWeLoveTheKingDayEv")(city);
      break;
    case X5_CITY_OCCUPIED:
      *out = s.get<Query>("_ZNK6CvCity12isOccupationEv")(city);
      break;
    case X5_CITY_VISIBLE_TO_OWNER:
      *out = s.get<bool (*)(const CvCity *, TeamTypes, bool)>(
          "_ZNK6CvCity9isVisibleE9TeamTypesb")(city, team(), false);
      break;
    case X5_CITY_OBSERVER_TEAM:
      *out = team() == s.get<TeamTypes (*)(const CvGame *)>(
                           "_ZNK6CvGame13getActiveTeamEv")(&game());
      break;
    case X5_CITY_DEBUG:
      *out = s.get<bool (*)(const CvGame *)>("_ZNK6CvGame11isDebugModeEv")(
          &game());
      break;
    default:
      throw std::runtime_error("unknown city effect getter");
    }
  });
}
extern "C" uint16_t x5GoGraphicsFirst(uintptr_t,uint32_t);
extern "C" uint16_t x5_city_crt_seed_draw(uintptr_t token,uint32_t seed) {
  x5abi::HostCallback callback;
  return x5GoGraphicsFirst(token,seed);
}
extern "C" int x5_city_effects(void *mod, void *base, void *source,uintptr_t token,
                               x5_city_effect_rows *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    using Names = std::vector<const char *>;
    auto rows = std::make_unique<Names>();
    auto getter=s.get<void (*)(CvCity *, ZoomLevelTypes, Names &)>(
        X5_CITY_EFFECT_GETTER);
    x5_crt_scope lease{};
    lease.getter = reinterpret_cast<uintptr_t>(getter);
    if (token && !x5_crt_enter(&lease,base,token)) throw std::runtime_error("graphics CRT getter is unbound or scope already active");
    try {getter(static_cast<CvCity *>(source),ZOOM_NORMAL,*rows);}
    catch (...) {if (token) x5_crt_leave(&lease);throw;}

    if (token && (!x5_crt_leave(&lease) || lease.phase != X5_CRT_DRAWN)) throw std::runtime_error("incomplete graphics CRT seed/draw in SDK getter");
    *out = {rows.get(), rows->data(), rows->size()};
    rows.release();
  });
}
extern "C" void x5_city_effects_drop(void *owner) {
  delete static_cast<std::vector<const char *> *>(owner);
}

extern "C" int x5_city_reveals(void *mod, void *base, int team,
                               const uintptr_t *cities, unsigned char *revealed,
                               size_t count, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto query = s.get<bool (*)(const CvCity *, TeamTypes, bool)>(
        "_ZNK6CvCity10isRevealedE9TeamTypesb");
    for (size_t i = 0; i < count; ++i) {
      revealed[i] = query(reinterpret_cast<const CvCity *>(cities[i]),
                          static_cast<TeamTypes>(team), true);
    }
  });
}

extern "C" int x5_detail_float(void *mod, void *base, const char *name,
                              float *value, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    *value = s.floatDefine(name);
  });
}
