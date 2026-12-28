//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "turn_log_player.h"
#include "CvMap.h"
#include "CvPlayerAI.h"
#include "CvPlot.h"
#include "CvTeamAI.h"
#include <cwchar>

namespace {
const CvPlayer &player(const x5world::Session &s, int32_t slot) {
  auto slots =
      s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
  if (slot < 0 || slot >= slots)
    throw std::runtime_error("Turn Log player outside SDK table");
  return s.get<CvPlayerAI &(*)(PlayerTypes)>(
      "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(slot));
}
}

extern "C" int x5_log_player_v1(void *mod, void *base, int32_t id,
                                x5_log_player *out, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto &p = player(s, id);
    out->team =
        s.get<TeamTypes (*)(const CvPlayer *)>("_ZNK8CvPlayer7getTeamEv")(&p);
    out->alive =
        s.get<bool (*)(const CvPlayer *)>("_ZNK8CvPlayer7isAliveEv")(&p);
    out->human =
        s.get<bool (*)(const CvPlayer *)>("_ZNK8CvPlayer7isHumanEv")(&p);
  });
}

extern "C" int x5_log_members_v1(void *mod, void *base, int32_t id,
                                 int32_t *out, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto slots =
        s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals12getMAX_TEAMSEv")(s.gc);
    if (id < 0 || id >= slots)
      throw std::runtime_error("Turn Log team outside SDK table");
    auto &team = s.get<CvTeamAI &(*)(TeamTypes)>(
        "_ZN8CvTeamAI13getTeamNonInlE9TeamTypes")(TeamTypes(id));
    *out =
        s.get<int (*)(const CvTeam *)>("_ZNK6CvTeam13getNumMembersEv")(&team);
  });
}


extern "C" int x5_log_name_v1(void *mod, void *base, int32_t id, int key,
                              const x5_wide **out, size_t *length,
                              x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto &p = player(s, id);
    auto text = key ? s.get<const wchar_t *(*)(const CvPlayer *)>(
                          "_ZNK8CvPlayer10getNameKeyEv")(&p)
                    : s.get<const wchar_t *(*)(const CvPlayer *, unsigned)>(
                          "_ZNK8CvPlayer7getNameEj")(&p, 0);
    if (!text)
      throw std::runtime_error("Turn Log player name unavailable");
    *out = reinterpret_cast<const x5_wide *>(text);
    *length = std::wcslen(text);
  });
}

extern "C" int x5_log_point_v1(void *mod, void *base, int x, int y, int team,
                               x5_log_point *out, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    const int teams =
        s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals12getMAX_TEAMSEv")(s.gc);
    if (team < 0 || team >= teams)
      throw std::runtime_error("invalid Turn Log team");
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    auto *plot = s.get<CvPlot *(*)(const CvMap *, int, int)>(
        "_ZNK5CvMap4plotEii")(&map, x, y);
    out->revealed = plot && s.get<bool (*)(const CvPlot *, TeamTypes, bool)>(
                                "_ZNK6CvPlot10isRevealedE9TeamTypesb")(
                                plot, TeamTypes(team), false);
    if (!out->revealed)
      return;
    auto xy = s.plots();
    out->x = xy.x(plot);
    out->y = xy.y(plot);
    const auto point =
        s.get<NiPoint3 (*)(const CvPlot *)>("_ZNK6CvPlot8getPointEv")(plot);
    out->px = point.x;
    out->py = point.y;
    out->pz = point.z;
    out->scale =
        s.get<float (*)(CvGlobals *)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc);
    out->travel = s.floatDefine("CAMERA_MAX_TRAVEL_DISTANCE");
  });
}
