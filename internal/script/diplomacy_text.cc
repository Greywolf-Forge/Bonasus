//go:build bts319 && linux && amd64 && cgo

#include "../session/world_bridge.hpp"
#include <cstdlib>
#include <cstring>
#include <cwchar>
#include <memory>

extern "C" int x5_diplomacy_word(void *mod,void *base,const char *field,int form,int our,wchar_t **out,x5_failure *fail) {
    return x5world::run(mod,base,fail,[&](const x5world::Session &s) {
        CvWString key, value;
        for(auto p=field;*p;++p)key.push_back(static_cast<unsigned char>(*p));
        auto replace=s.get<bool(*)(const CvWString&,int,CvWString&)>(
            our ? "_ZN15CvDllTranslator10replaceOurERK9CvWStringiRS0_" :
                  "_ZN15CvDllTranslator9replaceCtERK9CvWStringiRS0_");
        if(replace(key,form,value)) {
            *out=::wcsdup(value.c_str());
            if(!*out)throw std::bad_alloc();
        }
    });
}

extern "C" int x5_annual_trade(void *mod, void *base, int item, int *out, x5_failure *fail) {
    return x5world::run(mod, base, fail, [&](const x5world::Session &s) {
        *out = s.get<bool (*)(TradeableItems)>("_ZN6CvDeal8isAnnualE14TradeableItems")(TradeableItems(item));
    });
}

#include "CvPlayerAI.h"
extern "C" int x5_diplomacy_has_religion(void *mod, void *base, int id, int *out, x5_failure *fail) {
    return x5world::run(mod, base, fail, [&](const x5world::Session &s) {
        auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
            "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(id));
        *out = s.get<ReligionTypes (*)(const CvPlayer *)>(
            "_ZNK8CvPlayer16getStateReligionEv")(&player) != NO_RELIGION;
    });
}
