//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "font.h"
#include "CvArtFileMgr.h"
#include "CvGameTextMgr.h"
#include "CvDllTranslator.h"
#include <unordered_set>
#include <string_view>

extern "C" int x5_info_color_v1(void *mod, void *base, int id, float *out, x5_failure *error) {
    return x5world::run(mod,base,error,[&](const x5world::Session &s) {
        const auto &infos=s.infos<CvColorInfo>("_ZN9CvGlobals12getColorInfoEv");
        if(id<0 || size_t(id)>=infos.size() || !infos[id])throw std::runtime_error("color outside active ColorInfo catalog");
        const auto &v=s.get<const NiColorA&(*)(const CvColorInfo*)>("_ZNK11CvColorInfo8getColorEv")(infos[id]);
        out[0]=v.r;out[1]=v.g;out[2]=v.b;out[3]=v.a;
    });
}

extern "C" int x5_max_font_symbols_v1(void *mod,void *base,int *out,x5_failure *error){
    return x5world::run(mod,base,error,[&](const x5world::Session &s){
        *out=s.get<int(*)(const CvGlobals*)>("_ZNK9CvGlobals16getMaxNumSymbolsEv")(s.gc);
    });
}
extern "C" int x5_text_mgr_initialize_v1(void *mod,void *base,x5_failure *error){
    return x5world::run(mod,base,error,[&](const x5world::Session &s){
        auto &mgr=s.get<CvGameTextMgr&(*)()>("_ZN13CvGameTextMgr11GetInstanceEv")();
        s.get<void(*)(CvGameTextMgr*)>("_ZN13CvGameTextMgr10InitializeEv")(&mgr);
    });
}
extern "C" int x5_text_mgr_deinitialize_v1(void *mod,void *base,x5_failure *error){
    return x5world::run(mod,base,error,[&](const x5world::Session &s){
        auto &mgr=s.get<CvGameTextMgr&(*)()>("_ZN13CvGameTextMgr11GetInstanceEv")();
        s.get<void(*)(CvGameTextMgr*)>("_ZN13CvGameTextMgr12DeInitializeEv")(&mgr);
    });
}
extern "C" int x5_assign_fonts_v1(void *mod,void *base,int first,int pad,x5_failure *error){
    return x5world::run(mod,base,error,[&](const x5world::Session &s){
        if(pad<1)throw std::runtime_error("invalid GameFont padding divisor");
        if(s.infos<CvYieldInfo>("_ZN9CvGlobals12getYieldInfoEv").size()<NUM_YIELD_TYPES ||
           s.infos<CvCommerceInfo>("_ZN9CvGlobals15getCommerceInfoEv").size()<NUM_COMMERCE_TYPES)
            throw std::runtime_error("font assignment requires the active SDK's yield and commerce tables");
        auto &art=s.get<CvArtFileMgr&(*)()>("_ZN12CvArtFileMgr11GetInstanceEv")();
        auto tag=s.get<const char*(*)(const CvAssetInfoBase*)>("_ZNK15CvAssetInfoBase6getTagEv");
        std::unordered_set<std::string_view> tags;
        for(auto *item:art.getBonusArtInfo()) {
            auto *name=item?tag(item):nullptr;
            if(!name)throw std::runtime_error("null SDK bonus art tag");
            tags.insert(name);
        }
        auto bonusTag=s.get<const char*(*)(const CvBonusInfo*)>("_ZNK11CvBonusInfo15getArtDefineTagEv");
        for(auto *info:s.infos<CvBonusInfo>("_ZN9CvGlobals12getBonusInfoEv")){
            auto *name=info?bonusTag(info):nullptr;
            if(!name || (!tags.count(name) && !tags.count("ERROR")))throw std::runtime_error("bonus has no GameFont art or SDK fallback");
        }
        auto &mgr=s.get<CvGameTextMgr&(*)()>("_ZN13CvGameTextMgr11GetInstanceEv")();
        s.get<void(*)(CvGameTextMgr*,int,int)>("_ZN13CvGameTextMgr13assignFontIdsEii")(&mgr,first,pad);
    });
}
extern "C" int x5_translator_tags_v1(void *mod,void *base,uintptr_t token,x5_failure *error){
    return x5world::run(mod,base,error,[&](const x5world::Session &s){
        CvWString icon,our,ct,color,link,end,replacement;
        std::map<std::wstring,CvWString> icons,colors;
        auto init=s.get<decltype(&CvDllTranslator::initializeTags)>(
            "_ZN15CvDllTranslator14initializeTagsER9CvWStringS1_S1_S1_S1_S1_S1_RSt3mapINSt7__cxx1112basic_stringIwSt11char_traitsIwESaIwEEES0_St4lessIS8_ESaISt4pairIKS8_S0_EEESG_");
        init(icon,our,ct,color,link,end,replacement,icons,colors);
        std::vector<x5_font_tag> rows;
        rows.reserve(icons.size()+colors.size());
        for(const auto *table:{&icons,&colors})
            for(const auto &[key,value]:*table)
                rows.push_back({reinterpret_cast<const x5_wide*>(key.data()),reinterpret_cast<const x5_wide*>(value.data()),key.size(),value.size()});
        x5abi::HostCallback host;
        auto view=[](const CvWString &text) -> x5_font_text {
            return {reinterpret_cast<const x5_wide*>(text.data()),text.size()};
        };
        if(!x5_store_tags(token,rows.data(),rows.size(),{view(link),view(end),view(replacement)}))throw std::runtime_error("cannot publish SDK translator tags");
    });
}
