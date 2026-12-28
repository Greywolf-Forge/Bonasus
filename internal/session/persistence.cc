//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "persistence.h"

extern "C" int x5_quick_name(void* mod,void* base,const char** out,x5_failure* fail) {
    return x5world::run(mod,base,fail,[&](const x5world::Session& s){
        *out=s.get<const char*(*)(const CvGlobals*,const char*)>("_ZNK9CvGlobals15getDefineSTRINGEPKc")(s.gc,"QUICKSAVE");
        if(!*out || !**out)throw std::runtime_error("active SDK has no QUICKSAVE filename");
    });
}

extern "C" int x5_message_time_v1(void *mod, void *base, int32_t *duration,
                                  x5_failure *fail) {
  return x5world::run(mod, base, fail, [&](const x5world::Session &s) {
    *duration = s.get<int (*)(CvGlobals *)>(
        "_ZN9CvGlobals21getEVENT_MESSAGE_TIMEEv")(s.gc);
  });
}
