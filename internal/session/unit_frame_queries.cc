//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "unit_frame_queries.h"
#include "CvGameAI.h"


extern "C" int x5_frame_network_v1(void *mod,void *base,int *out,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s) {
  if(!out)throw std::runtime_error("null frame network result");
  auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
  *out=s.get<bool(*)(const CvGame*)>("_ZNK6CvGame20isNetworkMultiPlayerEv")(&game)?1:0;
 });
}
