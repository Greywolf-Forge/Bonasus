//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "trigger.h"
#include <cstring>

namespace {
x5_effect_info effect_info(const x5world::Session& sdk,int id,const char* wanted) {
    auto& effects=sdk.infos<CvEffectInfo>("_ZN9CvGlobals13getEffectInfoEv");
    if (id < 0 || size_t(id) >= effects.size() || !effects[id]) return {};
    auto* e=effects[id];
    auto type=sdk.get<const char*(*)(const CvInfoBase*)>("_ZNK10CvInfoBase7getTypeEv")(e);
    if (wanted && (!type || std::strcmp(wanted,type)!=0)) return {};
    auto scale=sdk.get<float(*)(const CvScalableInfo*)>("_ZNK14CvScalableInfo8getScaleEv")(e);
    return {type,e->getPath(),id,scale,e->getUpdateRate(),e->isProjectile(),1};
}
}

extern "C" int x5_named_effect_info(void* module,void* base,const char* name,x5_effect_info* result,x5_failure* err) {
    return x5world::run(module,base,err,[&](const x5world::Session& sdk){
        int id=sdk.get<x5info::Find>("_ZNK9CvGlobals20getInfoTypeForStringEPKcb")(sdk.gc,name,false);
        *result=effect_info(sdk,id,name);
    });
}

static int animation_effect_lookup(void* module,void* base,const char* name,x5_animation_effect_selection* result,int* other_family,x5_failure* err) {
    return x5world::run(module,base,err,[&](const x5world::Session& sdk){
        int id=sdk.get<x5info::Find>("_ZNK9CvGlobals20getInfoTypeForStringEPKcb")(sdk.gc,name,false);
        *result={id,0,0};
        if(other_family) *other_family=0;
        if(id<0) return;
        auto& effects=sdk.infos<CvEffectInfo>("_ZN9CvGlobals13getEffectInfoEv");
        auto* e=size_t(id)<effects.size() ? effects[id] : nullptr;
        if(other_family) {
            const char* type=e ? sdk.get<const char*(*)(const CvInfoBase*)>("_ZNK10CvInfoBase7getTypeEv")(e) : nullptr;
            if(!type || std::strcmp(type,name)!=0) {
                *other_family=1;
                result->id=-1;
                return;
            }
        }
        if(!e)
            throw std::runtime_error("animation effect name selected an unavailable CvEffectInfo entry");
        result->sticky=e->isSticky();
        if(!result->sticky) result->projectile=e->isProjectile();
    });
}

extern "C" int x5_animation_effect_lookup(void* module,void* base,const char* name,x5_animation_effect_selection* result,x5_failure* err) {
    return animation_effect_lookup(module,base,name,result,nullptr,err);
}

extern "C" int x5_checked_animation_effect_lookup(void* module,void* base,const char* name,x5_animation_effect_selection* result,int* other_family,x5_failure* err) {
    return animation_effect_lookup(module,base,name,result,other_family,err);
}


extern "C" int x5_effect_sticky_by_id(void* module,void* base,int id,int* result,x5_failure* err) {
    return x5world::run(module,base,err,[&](const x5world::Session& sdk){
        auto& effects=sdk.infos<CvEffectInfo>("_ZN9CvGlobals13getEffectInfoEv");
        if(id<0 || size_t(id)>=effects.size() || !effects[id])
            throw std::runtime_error("sticky effect definition was lost");
        *result=effects[id]->isSticky();
    });
}

extern "C" int x5_effect_info_by_id(void* module,void* base,int id,x5_effect_info* result,x5_failure* err) {
    return x5world::run(module,base,err,[&](const x5world::Session& sdk){
        *result=effect_info(sdk,id,nullptr);
        if(!result->valid) throw std::runtime_error("model effect definition was lost");
    });
}

void x5_trigger(uintptr_t token,void *module,void *base,int id,const NiPoint3& point,float rotation) {
    int disabled;
    {
        x5abi::HostCallback host;
        disabled=x5_graphics_option(token,GRAPHICOPTION_EFFECTS_DISABLED);
    }
    if(disabled<0) throw std::runtime_error("effect graphics preference unavailable");

    if(disabled) return;
    x5world::Session sdk(module,base);
    auto e=effect_info(sdk,id,nullptr);
    if(!e.valid) throw std::runtime_error("invalid SDK effect ID");
    x5abi::HostCallback host;
    if(!x5_effect_emit(token,id,const_cast<char*>(e.type),const_cast<char*>(e.path),e.scale,
           e.update_rate,e.projectile,point.x,point.y,point.z,rotation))
        throw std::runtime_error("effect publication failed");
}


extern "C" int x5_projectile_info_by_id(void* module,void* base,int id,x5_projectile_info* result,x5_failure* err) {
    return x5world::run(module,base,err,[&](const x5world::Session& sdk){
        auto& effects=sdk.infos<CvEffectInfo>("_ZN9CvGlobals13getEffectInfoEv");
        if(id<0 || size_t(id)>=effects.size() || !effects[id])
            throw std::runtime_error("projectile effect definition was lost");
        auto* e=effects[id];
        result->speed=e->getProjectileSpeed();
        result->arc=e->getProjectileArc();
    });
}
