//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "world_bridge.hpp"
#include "entity_audio_queries.h"
#include "CvMap.h"
#include "footstep.hpp"
#include "CvPlot.h"



extern "C" int x5_entity_audio_query_v1(void *mod, void *base, int32_t op, x5_entity_audio_value *out, x5_failure *error) {
 return x5world::run(mod, base, error, [&](const x5world::Session &s) {
  switch (op) {
   case X5_EQ_WRAP_X: case X5_EQ_WRAP_Y: case X5_EQ_WIDTH: case X5_EQ_HEIGHT: {
    auto &map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
    if (op==X5_EQ_WRAP_X) out->integer=s.wrapsX(map);
    else if (op==X5_EQ_WRAP_Y) out->integer=s.wrapsY(map);
    else if (op==X5_EQ_WIDTH) out->integer=s.get<int(*)(const CvMap*)>("_ZNK5CvMap12getGridWidthEv")(&map);
    else out->integer=s.get<int(*)(const CvMap*)>("_ZNK5CvMap13getGridHeightEv")(&map);
    break;
   }
   case X5_EQ_PLOT_SIZE: out->real=s.get<float(*)(CvGlobals*)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc); break;
   case X5_EQ_FOOTSTEP_COUNT: out->integer=s.get<int&(*)(CvGlobals*)>("_ZN9CvGlobals24getNumFootstepAudioTypesEv")(s.gc); break;
   default: throw std::runtime_error("unknown entity audio SDK query");
  }
 });
}
extern "C" int x5_entity_footstep_name_v1(void *mod, void *base, int32_t id, const char **out, x5_failure *error) {
 return x5world::run(mod, base, error, [&](const x5world::Session &s) {
  const auto count=s.get<int&(*)(CvGlobals*)>("_ZN9CvGlobals24getNumFootstepAudioTypesEv")(s.gc);
  if(id<0 || id>=count) throw std::runtime_error("entity Footstep index outside current SDK catalog");
  *out=s.get<CvString&(*)(CvGlobals*,int)>("_ZN9CvGlobals20getFootstepAudioTagsEi")(s.gc,id).c_str();
 });
}
extern "C" int x5_entity_footstep_script_v2(void *mod, void *base, float x, float y, int32_t tag, x5_footstep_result *out, x5_failure *error) {
 return x5world::run(mod, base, error, [&](const x5world::Session &s) {
  *out=x5world::readFootstep(s,x,y,tag);
 });
}
