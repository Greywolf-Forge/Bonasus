//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "sign_graph_queries.h"
#include "world_bridge.hpp"
#include "CvMap.h"
#include "CvPlot.h"
#include "CvPlayerAI.h"
#include "CvInitCore.h"

extern "C" int x5_sign_plot_ref_v1(void* mod,void* base,int32_t x,int32_t y,uintptr_t* out,x5_failure* failure) {
 return x5world::run(mod,base,failure,[&](const x5world::Session& s) {
  auto& map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
  auto* plot=s.get<CvPlot*(*)(const CvMap*,int,int)>("_ZNK5CvMap4plotEii")(&map,x,y);
  if(!plot)throw std::runtime_error("Sign constructor reached no current SDK plot");
  *out=reinterpret_cast<uintptr_t>(plot);
 });
}
extern "C" int x5_sign_point_v1(void* mod,void* base,uintptr_t plot,float* out,x5_failure* failure) {
 return x5world::run(mod,base,failure,[&](const x5world::Session& s) {
  if(!plot)throw std::runtime_error("Sign point requires its physical SDK plot");
  const auto point=s.get<NiPoint3(*)(const CvPlot*)>("_ZNK6CvPlot8getPointEv")(reinterpret_cast<const CvPlot*>(plot));
  out[0]=point.x;out[1]=point.y;out[2]=point.z;
 });
}
extern "C" int x5_sign_primary_v1(void* mod,void* base,int32_t owner,float* out,x5_failure* failure) {
 return x5world::run(mod,base,failure,[&](const x5world::Session& s) {
  if(owner<0 || owner>=s.playerCount())throw std::runtime_error("Sign color owner outside actual SDK roster");
  auto& player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(owner));
  auto palette=s.get<PlayerColorTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer14getPlayerColorEv")(&player);
  const auto& palettes=s.infos<CvPlayerColorInfo>("_ZN9CvGlobals18getPlayerColorInfoEv");
  if(palette<0 || size_t(palette)>=palettes.size() || !palettes[palette])throw std::runtime_error("Sign palette outside actual SDK catalog");
  auto primary=s.get<ColorTypes(*)(const CvPlayerColorInfo*)>("_ZNK17CvPlayerColorInfo19getColorTypePrimaryEv")(palettes[palette]);
  const auto& colors=s.infos<CvColorInfo>("_ZN9CvGlobals12getColorInfoEv");
  if(primary<0 || size_t(primary)>=colors.size() || !colors[primary])throw std::runtime_error("Sign primary outside actual SDK catalog");
  const auto& color=s.get<const NiColorA&(*)(const CvColorInfo*)>("_ZNK11CvColorInfo8getColorEv")(colors[primary]);
  out[0]=color.r;out[1]=color.g;out[2]=color.b;out[3]=color.a;
 });
}
extern "C" int x5_sign_pitboss_v1(void* mod,void* base,int32_t* out,x5_failure* failure) {
 return x5world::run(mod,base,failure,[&](const x5world::Session& s) {
  auto& core=s.get<CvInitCore&(*)(CvGlobals*)>("_ZN9CvGlobals11getInitCoreEv")(s.gc);
  *out=s.get<bool(*)(const CvInitCore*)>("_ZNK10CvInitCore10getPitbossEv")(&core)?1:0;
 });
}
