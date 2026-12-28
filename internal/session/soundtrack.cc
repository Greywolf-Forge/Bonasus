//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "CvPlayerAI.h"
#include "CvGameAI.h"
#include "soundtrack.h"
#include <cstring>

extern "C" int32_t x5_soundtrack_dirty_bit(){return Soundtrack_DIRTY_BIT;}



extern "C" int x5_world_music(void *mod,void *base,int mode,int32_t previous,int32_t *value,int32_t *packed,char **overrideName,x5_failure *f){
 return x5world::run(mod,base,f,[&](const x5world::Session&s){
  auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
  const auto active=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
  if(active<0 || active>=s.playerCount())throw std::runtime_error("world soundtrack has no active player");
  auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(active);
  const int era=s.get<EraTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer13getCurrentEraEv")(&player);
  const auto count=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getNumEraInfosEv")(s.gc);
  const auto &eras=s.infos<CvEraInfo>("_ZN9CvGlobals10getEraInfoEv");
  if(era<0 || era>=count || static_cast<size_t>(count)!=eras.size() || !eras[era])throw std::runtime_error("invalid world soundtrack era");
  switch(mode){
  case 0:
    *value=s.get<int(*)(const CvGame*)>("_ZNK6CvGame18getSoundtrackSpaceEv")(&game);break;
  case 1:
    *value=s.get<int(*)(const CvGame*,EraTypes,int)>("_ZNK6CvGame17getNextSoundtrackE8EraTypesi")(&game,static_cast<EraTypes>(previous%count),previous/count);
    *packed=static_cast<int32_t>(uint32_t(count)*uint32_t(*value)+uint32_t(era));break;
  case 2:{
    CvString name;
    if(s.get<bool(*)(const CvGame*,CvString&)>("_ZNK6CvGame20isSoundtrackOverrideER8CvString")(&game,name)){
      *overrideName=::strdup(name.c_str());if(!*overrideName)throw std::bad_alloc();
    }
    break;
  }
  default:throw std::runtime_error("invalid soundtrack operation");
  }
 });
}
