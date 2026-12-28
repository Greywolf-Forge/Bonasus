//go:build bts319 && linux && amd64 && cgo

#include "info_bridge.hpp"
#include "post_menu.h"
#include "xml_context.hpp"
#include <cstdio>
using namespace x5info;
namespace {
#include "globals/menu_stages.inc"

template<class F> int checked(x5_failure *err,F operation) {
    try { operation(); return 1; }
    catch (const std::exception& e) {std::snprintf(err->text,sizeof(err->text),"%s",e.what());}
    catch (...) {std::snprintf(err->text,sizeof(err->text),"unknown post-menu SDK error");}
    return 0;
}
template<class T> x5_info_types names(void *module,void *base,CvGlobals *gc,const std::vector<T*>& list) {
    auto get=symbol<GetType>(module,base,"_ZNK10CvInfoBase7getTypeEv");
    auto text=symbol<TextKey>(module,base,"_ZNK10CvInfoBase14getTextKeyWideEv");
    auto find=symbol<Find>(module,base,"_ZNK9CvGlobals20getInfoTypeForStringEPKcb");
    return snapshot(list,gc,get,text,find);
}
}
extern "C" int x5_actions_pre_menu_v1() { return actions_pre_menu; }
extern "C" const char *x5_post_keys_v1() {
    return
#include "x5_post_keys.inc"
    ;
}
extern "C" int x5_post_symbol_v1(void *module,void *base,char *key,const char **name,int32_t *value,x5_failure *err) {
    *name=nullptr;
    return checked(err,[&]{
        x5abi::SDKScope sdk;
        auto *gc=symbol<CvGlobals*>(module,base,"gGlobals");
        auto get=symbol<const char *(*)(const CvGlobals*,const char*)>(module,base,"_ZNK9CvGlobals15getDefineSTRINGEPKc");
        *name=get(gc,key);
        if (!*name) throw std::runtime_error(std::string("missing SDK string define ")+key);
        *value=symbol<Find>(module,base,"_ZNK9CvGlobals20getInfoTypeForStringEPKcb")(gc,*name,true);
    });
}
extern "C" int x5_apply_post_defines_v1(void *module,void *base,x5_failure *err) {
    return checked(err,[&]{
        x5abi::SDKScope sdk;
        load_family(module,base,"_ZN16CvXMLLoadUtility27SetPostGlobalsGlobalDefinesEv");
    });
}
extern "C" int x5_landscape_v1(void *module,void *base,x5_info_types *out,x5_failure *err) {
    *out={};
    return checked(err,[&]{
        x5xml::ReadScope scope(x5xml::Contract::Landscape);
        auto *gc=symbol<CvGlobals*>(module,base,"gGlobals");
        auto &list=symbol<std::vector<CvLandscapeInfo*>&(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals16getLandscapeInfoEv")(gc);
        if (list.empty()==landscape_pre_menu) throw std::runtime_error("unexpected SDK pre-menu landscape state");
        const auto previous=list;
        load_family(module,base,"_ZN16CvXMLLoadUtility24SetupGlobalLandscapeInfoEv");
        scope.check();
        if (list.empty() || (landscape_pre_menu && list!=previous))
            throw std::runtime_error("missing or replaced SDK landscape records");
        *out=names(module,base,gc,list);
    });
}
extern "C" int x5_post_menu_v1(void *module,void *base,x5_info_types *out,int32_t *count,x5_failure *err) {
    *out={};
    return checked(err,[&]{
        x5xml::ReadScope scope(x5xml::Contract::PostMenu);
        auto *gc=symbol<CvGlobals*>(module,base,"gGlobals");
        auto &actions=symbol<std::vector<CvActionInfo*>&(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals13getActionInfoEv")(gc);
        auto &missions=symbol<std::vector<CvMissionInfo*>&(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals14getMissionInfoEv")(gc);
        if (actions.empty()==actions_pre_menu || missions.empty()==missions_pre_menu)
            throw std::runtime_error("unexpected SDK pre-menu action or mission state");
        const auto previous_actions=actions;
        const auto previous_missions=missions;
        load_family(module,base,"_ZN16CvXMLLoadUtility19LoadPostMenuGlobalsEv");
        scope.check();
        if (actions.empty() || missions.empty() || (actions_pre_menu && previous_actions!=actions)
            || (missions_pre_menu && previous_missions!=missions))
            throw std::runtime_error("missing or replaced SDK action or mission records");
        if (actions.size()>std::numeric_limits<int32_t>::max()) throw std::runtime_error("action list exceeds SDK int32");
        *count=static_cast<int32_t>(actions.size());
        *out=names(module,base,gc,missions);
    });
}
