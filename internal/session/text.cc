//go:build bts319 && linux && amd64 && cgo

#include "text.h"
#include "world_bridge.hpp"
#include "xml_context.hpp"
#include "CvGameCoreDLL.h"
#include "CvDLLXMLIFaceBase.h"
#include "FVariableSystem.h"
#include "CvXMLLoadUtility.h"
#include <cstdio>
#include "../gamecore/sdk_symbol.hpp"
#include <memory>
#include <stdexcept>

namespace {
template<typename T> T entry(void *module,void *base,const char *name) {
    return x5abi::sdk_symbol<T>(module, base, name);
}
}

extern "C" int x5_game_text_v1(void *module,void *base,int32_t language,x5_failure *fail) {
    try {
        x5abi::SDKScope scope;
        using L=CvXMLLoadUtility;
        auto ctor=entry<void(*)(L*)>(module,base,"_ZN16CvXMLLoadUtilityC1Ev");
        auto dtor=entry<void(*)(L*)>(module,base,"_ZN16CvXMLLoadUtilityD1Ev");
        auto load=entry<bool(*)(L*)>(module,base,"_ZN16CvXMLLoadUtility14LoadGlobalTextEv");
        auto actual_languages=entry<const int*>(module,base,"_ZN10CvGameText13NUM_LANGUAGESE");
        x5xml::ReadScope reading(x5xml::Contract::GlobalText);
#ifdef X5_SDK_RANGE
        int maximum=*actual_languages;
#else
        auto gc=entry<CvGlobals*>(module,base,"gGlobals");
        auto get=entry<int(*)(CvGlobals*,const char*)>(module,base,"_ZNK9CvGlobals12getDefineINTEPKc");

        int maximum=get(gc,"MAX_NUM_LANGUAGES");
#endif
        if(maximum<=0 || language>=maximum) throw std::runtime_error("language outside active SDK text table");
        alignas(L) unsigned char storage[sizeof(L)];
        auto *loader=reinterpret_cast<L*>(storage);
        ctor(loader);
        std::unique_ptr<L,decltype(dtor)> owner(loader,dtor);
        if(!load(loader)) throw std::runtime_error("SDK LoadGlobalText failed");
        owner.reset();
        reading.check();
        if (language>=*actual_languages) throw std::runtime_error("selected language not present in SDK text catalog");
        return 1;
    } catch (const std::exception &e) {std::snprintf(fail->text,sizeof(fail->text),"%s",e.what());}
      catch (...) {std::snprintf(fail->text,sizeof(fail->text),"unknown SDK GameText exception");}
    return 0;
}

extern "C" int x5_text_language_count_v1(void *module, void *base, int32_t *count, x5_failure *fail) {
    return x5world::run(module,base,fail,[&](const x5world::Session& s) {
        *count=*s.get<const int*>("_ZN10CvGameText13NUM_LANGUAGESE");
    });
}

extern "C" int x5_text_infos_reset_v1(void *module, void *base, x5_failure *fail) {
    return x5world::run(module,base,fail,[](const x5world::Session& s) {
        s.get<void(*)(CvGlobals*)>("_ZN9CvGlobals10infosResetEv")(s.gc);
    });
}



extern "C" int x5_text_finish_enabled_v1(void *module,void *base,int32_t *out,x5_failure *fail) {
    try {
        if(!out)throw std::runtime_error("missing finishText flag output");
        auto gc=entry<CvGlobals*>(module,base,"gGlobals");
        *out=entry<int(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals27getUSE_FINISH_TEXT_CALLBACKEv")(gc);
        return 1;
    } catch (const std::exception &e) {std::snprintf(fail->text,sizeof(fail->text),"%s",e.what());}
      catch (...) {std::snprintf(fail->text,sizeof(fail->text),"unknown finishText flag exception");}
    return 0;
}
