//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "private_leader_queries.h"
#include "world_bridge.hpp"
#include "CvArtFileMgr.h"
#include "CvPlayerAI.h"

namespace {
const CvArtInfoLeaderhead *leader_art(const x5world::Session &s, int32_t id) {
 const int count = s.get<int (*)(CvGlobals *)>(
  "_ZN9CvGlobals21getNumLeaderHeadInfosEv")(s.gc);
 if (id < 0 || id >= count)
  throw std::runtime_error("PrivateLeaderhead outside the active SDK catalog");
 const auto &info = s.get<CvLeaderHeadInfo &(*)(CvGlobals *, LeaderHeadTypes)>(
  "_ZN9CvGlobals17getLeaderHeadInfoE15LeaderHeadTypes")(s.gc, LeaderHeadTypes(id));
 const auto *art = s.get<const CvArtInfoLeaderhead *(*)(const CvLeaderHeadInfo *)>(
  "_ZNK16CvLeaderHeadInfo10getArtInfoEv")(&info);
 if (!art)
  throw std::runtime_error("PrivateLeaderhead SDK ArtInfo is NULL");
 return art;
}
}

extern "C" int x5_private_leader_string(void *mod, void *base, int32_t leader,
 int field, const char **out, x5_failure *failure) {
 return x5world::run(mod, base, failure, [&](const x5world::Session &s) {
  if (field == X5_PRIVATE_LEADER_RANDOM_NIF) {
   *out = s.get<const char *(*)(const CvGlobals *, const char *)>(
    "_ZNK9CvGlobals15getDefineSTRINGEPKc")(s.gc, "LEADERHEAD_RANDOM");
   return;
  }
  const auto *art = leader_art(s, leader);
  switch (field) {
  case X5_PRIVATE_LEADER_NIF:
   *out = s.get<const char *(*)(const CvArtInfoAsset *)>(
    "_ZNK14CvArtInfoAsset6getNIFEv")(art);
   break;
  case X5_PRIVATE_LEADER_KFM:
   *out = s.get<const char *(*)(const CvArtInfoAsset *)>(
    "_ZNK14CvArtInfoAsset6getKFMEv")(art);
   break;
  case X5_PRIVATE_LEADER_NO_SHADER_NIF:
   *out = s.get<const char *(*)(const CvArtInfoLeaderhead *)>(
    "_ZNK19CvArtInfoLeaderhead14getNoShaderNIFEv")(art);
   break;
  case X5_PRIVATE_LEADER_BACKGROUND_KFM:
   *out = s.get<const char *(*)(const CvArtInfoLeaderhead *)>(
    "_ZNK19CvArtInfoLeaderhead16getBackgroundKFMEv")(art);
   break;
  default:
   throw std::runtime_error("unknown PrivateLeaderhead SDK string field");
  }
 });
}

extern "C" int x5_private_leader_misc_string(void *mod, void *base,
 const char *tag, int field, const char **out, x5_failure *failure) {
 return x5world::run(mod, base, failure, [&](const x5world::Session &s) {
  auto &mgr = s.get<CvArtFileMgr &(*)()>("_ZN12CvArtFileMgr11GetInstanceEv")();
  const auto *art = s.get<CvArtInfoMisc *(*)(const CvArtFileMgr *, const char *)>(
   "_ZNK12CvArtFileMgr14getMiscArtInfoEPKc")(&mgr, tag);
  if (!art)
   throw std::runtime_error(std::string("PrivateLeaderhead missing SDK MiscArt ") + tag);
  switch (field) {
  case X5_PRIVATE_LEADER_MISC_NIF:
   *out = s.get<const char *(*)(const CvArtInfoAsset *)>(
    "_ZNK14CvArtInfoAsset6getNIFEv")(art);
   break;
  case X5_PRIVATE_LEADER_MISC_KFM:
   *out = s.get<const char *(*)(const CvArtInfoAsset *)>(
    "_ZNK14CvArtInfoAsset6getKFMEv")(art);
   break;
  default:
   throw std::runtime_error("unknown PrivateLeaderhead SDK MiscArt field");
  }
 });
}

extern "C" int x5_private_leader_animation_count(void *mod, void *base,
 int32_t *out, x5_failure *failure) {
 return x5world::run(mod, base, failure, [&](const x5world::Session &s) {
  *out = s.get<int (*)(const CvGlobals *)>(
   "_ZNK9CvGlobals23getNUM_LEADERANIM_TYPESEv")(s.gc);
 });
}

extern "C" int x5_private_leader_player(void *mod, void *base, int32_t player,
 int32_t other, int32_t *leader, int32_t *attitude, x5_failure *failure) {
 return x5world::run(mod, base, failure, [&](const x5world::Session &s) {
  const int count = s.playerCount();
  if (player < 0 || player >= count || other < 0 || other >= count || player == other)
   throw std::runtime_error("invalid leaderhead player pair");
  const auto &p = s.get<CvPlayerAI &(*)(PlayerTypes)>(
   "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(player));
  if (leader)
   *leader = s.get<LeaderHeadTypes (*)(const CvPlayer *)>(
    "_ZNK8CvPlayer13getLeaderTypeEv")(&p);
  if (attitude)
   *attitude = s.get<AttitudeTypes (*)(const CvPlayerAI *, PlayerTypes, bool)>(
    "_ZNK10CvPlayerAI14AI_getAttitudeE11PlayerTypesb")(&p, PlayerTypes(other), true);
 });
}
