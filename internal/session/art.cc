//go:build bts319 && linux && amd64 && cgo

#include "art.h"
#include "xml_context.hpp"
#include "CvGameCoreDLL.h"
#include "FVariableSystem.h"
#include "CvXMLLoadUtility.h"
#include "CvArtFileMgr.h"
#include <cstdio>
#include <cstring>
#include "../gamecore/sdk_symbol.hpp"
#include <memory>
#include <stdexcept>

namespace {
template<class T> T bind(void *mod,void *base,const char *name) {
    return x5abi::sdk_symbol<T>(mod, base, name);
}
template<class F> int check(x5_failure *error,F operation) {
    try {operation();return 1;}
    catch (const std::exception &e){std::snprintf(error->text,sizeof(error->text),"%s",e.what());}
    catch (...){std::snprintf(error->text,sizeof(error->text),"unexpected SDK art error");}
    return 0;
}
bool empty(CvArtFileMgr *mgr) {
#define X5_ART_FAMILY(Name) if (!mgr->get##Name##ArtInfo().empty()) return false;
#include "x5_art.inc"
#undef X5_ART_FAMILY
    return true;
}
}

struct x5_art {
    void *module,*base;
    CvArtFileMgr *mgr;
    void (*deinit)(CvArtFileMgr*);
    std::vector<x5_art_family> families;
    std::vector<x5_unit_art> units;
};

extern "C" x5_art *x5_art_init_v1(void *mod,void *base,x5_failure *error){
    x5_art *result=nullptr;
    check(error,[&]{
        x5abi::SDKScope sdk;
        auto state=std::make_unique<x5_art>();
        state->module=mod;state->base=base;
        auto get=bind<CvArtFileMgr&(*)()>(mod,base,"_ZN12CvArtFileMgr11GetInstanceEv");
        auto init=bind<void(*)(CvArtFileMgr*)>(mod,base,"_ZN12CvArtFileMgr4InitEv");
        state->deinit=bind<void(*)(CvArtFileMgr*)>(mod,base,"_ZN12CvArtFileMgr6DeInitEv");
        state->mgr=&get();
        if (!empty(state->mgr))throw std::runtime_error("SDK art collections already populated");
        try { init(state->mgr); }
        catch (...) {


            state->deinit(state->mgr);
            throw;
        }
        result=state.release();
    });
    return result;
}
extern "C" int x5_art_load_v1(x5_art *h,x5_failure *error){
    return check(error,[&]{
        auto ctor=bind<void(*)(CvXMLLoadUtility*)>(h->module,h->base,"_ZN16CvXMLLoadUtilityC1Ev");
        auto dtor=bind<void(*)(CvXMLLoadUtility*)>(h->module,h->base,"_ZN16CvXMLLoadUtilityD1Ev");
        auto load=bind<bool(*)(CvXMLLoadUtility*)>(h->module,h->base,"_ZN16CvXMLLoadUtility19SetGlobalArtDefinesEv");
        x5xml::ReadScope scope(x5xml::Contract::ArtDefines);
        alignas(CvXMLLoadUtility) unsigned char space[sizeof(CvXMLLoadUtility)];
        auto *loader=reinterpret_cast<CvXMLLoadUtility*>(space);
        ctor(loader);
        std::unique_ptr<CvXMLLoadUtility,decltype(dtor)> owned(loader,dtor);
        if(!load(loader))throw std::runtime_error("SDK refused SetGlobalArtDefines");
        owned.reset();
        scope.check();
    });
}
extern "C" int x5_art_build_v1(x5_art *h,x5_art_view *out,x5_failure *error){
    return check(error,[&]{
        x5abi::SDKScope sdk;
        auto build=bind<void(*)(CvArtFileMgr*)>(h->module,h->base,"_ZN12CvArtFileMgr20buildArtFileInfoMapsEv");
        auto tag=bind<const char*(*)(const CvAssetInfoBase*)>(h->module,h->base,"_ZNK15CvAssetInfoBase6getTagEv");
        auto nif=bind<const char*(*)(const CvArtInfoAsset*)>(h->module,h->base,"_ZNK14CvArtInfoAsset6getNIFEv");
        auto kfm=bind<const char*(*)(const CvArtInfoAsset*)>(h->module,h->base,"_ZNK14CvArtInfoAsset6getKFMEv");
        auto lookup=bind<CvArtInfoUnit*(*)(const CvArtFileMgr*,const char*)>(h->module,h->base,"_ZNK12CvArtFileMgr14getUnitArtInfoEPKc");
        using AudioID=int(*)(const CvArtInfoUnit*);
        auto action=bind<AudioID>(h->module,h->base,"_ZNK13CvArtInfoUnit22getActionSoundScriptIdEv");
        auto selection=bind<AudioID>(h->module,h->base,"_ZNK13CvArtInfoUnit25getSelectionSoundScriptIdEv");
        auto patrol=bind<AudioID>(h->module,h->base,"_ZNK13CvArtInfoUnit17getPatrolSoundTagEv");
        h->families.clear();


#define X5_ART_FAMILY(Name) { const auto &items=h->mgr->get##Name##ArtInfo(); \
        for(auto *item:items) if(!item || !tag(item) || !*tag(item))throw std::runtime_error("unnamed SDK art map entry in " #Name); \
        h->families.push_back({#Name,items.size()}); }
#include "x5_art.inc"
#undef X5_ART_FAMILY
        build(h->mgr);
        h->units.clear();
        for(auto *unit:h->mgr->getUnitArtInfo()){
            const char *id=tag(unit);
            if(lookup(h->mgr,id)!=unit)throw std::runtime_error("SDK art tag mapped to a different record");
            h->units.push_back({id,nif(unit),kfm(unit),action(unit),selection(unit),patrol(unit)});
        }
        const char *theme=nullptr;
        for (auto *item:h->mgr->getMiscArtInfo()) {
            if (std::strcmp(tag(item),"DEFAULT_THEME_NAME") != 0) continue;
            auto misc=bind<CvArtInfoMisc*(*)(const CvArtFileMgr*,const char*)>(h->module,h->base,"_ZNK12CvArtFileMgr14getMiscArtInfoEPKc");
            auto path=bind<const char*(*)(const CvAssetInfoBase*)>(h->module,h->base,"_ZNK15CvAssetInfoBase7getPathEv");
            theme=path(misc(h->mgr,"DEFAULT_THEME_NAME"));
            break;
        }
        *out={h->families.data(),h->families.size(),h->units.data(),h->units.size(),theme};
    });
}
extern "C" int x5_art_close_v1(x5_art *art,x5_failure *error){
    std::unique_ptr<x5_art> h(art);
    return check(error,[&]{
        x5abi::SDKScope sdk;h->deinit(h->mgr);
        if(!empty(h->mgr))throw std::runtime_error("SDK art collections survived DeInit");
    });
}
