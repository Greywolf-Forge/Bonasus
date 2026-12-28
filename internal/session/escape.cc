//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "ground_input.h"
#include "CvDLLUtilityIFaceBase.h"
#include "CvDLLInterfaceIFaceBase.h"

extern "C" int x5_escape_prefix(void* module,void* base,int* outcome,x5_failure* f){
    return x5world::run(module,base,f,[&](const x5world::Session& s){
        auto *utility=s.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
        auto *iface=utility->getInterfaceIFace();
        if(iface->isCitySelection()){iface->clearSelectedCities();*outcome=1;return;}
        *outcome=iface->isFocused()?2:0;
    });
}
