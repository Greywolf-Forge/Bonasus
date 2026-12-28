//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "attachable.h"
#include <cstring>

namespace {
const CvAttachableInfo* attachable_at(const x5world::Session& sdk,int id) {
    auto& rows=sdk.infos<CvAttachableInfo>("_ZN9CvGlobals17getAttachableInfoEv");
    if(id<0 || size_t(id)>=rows.size() || !rows[id]) return nullptr;
    return rows[id];
}
const CvAttachableInfo* attachable(const x5world::Session& sdk,const char* wanted,int& id) {
    id=sdk.get<x5info::Find>("_ZNK9CvGlobals20getInfoTypeForStringEPKcb")(sdk.gc,wanted,false);
    auto* row=attachable_at(sdk,id);
    if(!row) return nullptr;
    auto type=sdk.get<const char*(*)(const CvInfoBase*)>("_ZNK10CvInfoBase7getTypeEv")(row);
    if(!type || std::strcmp(type,wanted)!=0) return nullptr;
    return row;
}
}



extern "C" int x5_named_attachable_path(void* module,void* base,const char* name,x5_attachable_path* out,x5_failure* err) {
    return x5world::run(module,base,err,[&](const x5world::Session& sdk){
        *out={};
        int id=-1;
        if(auto* row=attachable(sdk,name,id)) {
            auto type=sdk.get<const char*(*)(const CvInfoBase*)>("_ZNK10CvInfoBase7getTypeEv")(row);
            *out={type,row->getPath(),id,1};
        }
    });
}
extern "C" int x5_attachable_scale(void* module,void* base,int id,float* scale,int* valid,x5_failure* err) {
    return x5world::run(module,base,err,[&](const x5world::Session& sdk){
        *valid=0;
        if(auto* row=attachable_at(sdk,id)) {
            *scale=sdk.get<float(*)(const CvScalableInfo*)>("_ZNK14CvScalableInfo8getScaleEv")(static_cast<const CvScalableInfo*>(row));
            *valid=1;
        }
    });
}
