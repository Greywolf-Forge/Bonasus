//go:build bts319 && linux && amd64 && cgo

#include "info_bridge.hpp"
#include "xml_context.hpp"
#include "globals/menu_stages.inc"
#ifdef X5_RETAINED_XML_LOADER
void x5_load_session_menu(void *module, void *base, CvGlobals *gc);
#endif
#include <cstdio>
using namespace x5info;


extern "C" void x5_free_info_rows_v1(x5_info_types *rows) {
    delete[] rows->items;
    *rows={};
}
extern "C" int x5_load_basic_v1(void *module,void *base,x5_failure *err) {
    try {
        auto *gc=symbol<CvGlobals*>(module,base,"gGlobals");
        auto concepts=symbol<InfoList>(module,base,"_ZN9CvGlobals14getConceptInfoEv");
        auto new_concepts=symbol<InfoList>(module,base,"_ZN9CvGlobals17getNewConceptInfoEv");
        auto combat=symbol<InfoList>(module,base,"_ZN9CvGlobals17getUnitCombatInfoEv");
        x5xml::ReadScope scope(x5xml::Contract::BasicInfos);
        if (!concepts(gc).empty() || !new_concepts(gc).empty() || !combat(gc).empty())
            throw std::runtime_error("basic SDK Info arrays already have an owner");
        load_family(module,base,"_ZN16CvXMLLoadUtility14LoadBasicInfosEv");
        scope.check();
        return 1;
    } catch(const std::exception &e) {std::snprintf(err->text,sizeof(err->text),"%s",e.what());}
      catch(...) {std::snprintf(err->text,sizeof(err->text),"unexpected SDK BasicInfos failure");}
    return 0;
}



extern "C" int x5_basic_family_v1(void *module,void *base,const char *name,x5_info_types *out,x5_failure *err) {
    *out={};
    try {
        x5abi::SDKScope sdk;
        std::string family(name);
        if (family.size()<5 || family.compare(family.size()-4,4,"Info") ||
            family.find_first_not_of("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_")!=std::string::npos)
            throw std::runtime_error("invalid SDK BasicInfos row name: "+family);
        const std::string member="get"+family;
        const std::string entry="_ZN9CvGlobals"+std::to_string(member.size())+member+"Ev";
        auto *gc=symbol<CvGlobals*>(module,base,"gGlobals");
        const auto &items=symbol<InfoList>(module,base,entry.c_str())(gc);
        *out=snapshot(items,gc,symbol<GetType>(module,base,"_ZNK10CvInfoBase7getTypeEv"),
            symbol<TextKey>(module,base,"_ZNK10CvInfoBase14getTextKeyWideEv"),
            symbol<Find>(module,base,"_ZNK9CvGlobals20getInfoTypeForStringEPKcb"));
        return 1;
    } catch(const std::exception &e) {std::snprintf(err->text,sizeof(err->text),"%s",e.what());}
      catch(...) {std::snprintf(err->text,sizeof(err->text),"unexpected SDK basic family failure");}
    return 0;
}

namespace {


template<class T> constexpr auto graphic_records(int) -> decltype(int(T::NUM_GRAPHICOPTION_UNBOUNDED_TYPES)) {
    return T::NUM_GRAPHICOPTION_UNBOUNDED_TYPES;
}
template<class T> constexpr int graphic_records(...) { return T::NUM_GRAPHICOPTION_TYPES; }
constexpr int graphic_catalog = graphic_records<GraphicOptionTypes>(0);
static_assert(graphic_catalog >= NUM_GRAPHICOPTION_TYPES);

template<class Item> int read_options(void *module,void *base,x5_info_types *out,x5_failure *err,
                                      const char *load_name,const char *items_name,int expected,
                                      const char *default_name) {
    *out={};
    try {
        auto *gc=symbol<CvGlobals*>(module,base,"gGlobals");
        auto entries=symbol<std::vector<Item*>&(*)(CvGlobals*)>(module,base,items_name);
        auto get_default=symbol<bool(*)(const Item*)>(module,base,default_name);
        auto get=symbol<GetType>(module,base,"_ZNK10CvInfoBase7getTypeEv");
        auto text=symbol<TextKey>(module,base,"_ZNK10CvInfoBase14getTextKeyWideEv");
        auto find=symbol<Find>(module,base,"_ZNK9CvGlobals20getInfoTypeForStringEPKcb");
        x5xml::ReadScope scope(x5xml::Contract::OptionInfos);
        if (!entries(gc).empty()) throw std::runtime_error("SDK option family already populated");
        load_family(module,base,load_name);
        scope.check();
        if (expected<0 || static_cast<size_t>(expected)!=entries(gc).size())
            throw std::runtime_error(std::string(items_name)+": expected "+std::to_string(expected)+
                                     " SDK option records, got "+std::to_string(entries(gc).size()));
        *out=snapshot(entries(gc),gc,get,text,find,get_default);
        return 1;
    } catch (const std::exception &e) {std::snprintf(err->text,sizeof(err->text),"%s",e.what());}
      catch (...) {std::snprintf(err->text,sizeof(err->text),"unexpected SDK option failure");}
    return 0;
}
}
extern "C" int x5_player_options_v1(void *module,void *base,x5_info_types *out,x5_failure *err) {
    return read_options<CvPlayerOptionInfo>(module,base,out,err,
        "_ZN16CvXMLLoadUtility17LoadPlayerOptionsEv","_ZN9CvGlobals19getPlayerOptionInfoEv",
        NUM_PLAYEROPTION_TYPES,"_ZNK18CvPlayerOptionInfo10getDefaultEv");
}
extern "C" int x5_graphic_options_v1(void *module,void *base,x5_info_types *out,x5_failure *err) {
    return read_options<CvGraphicOptionInfo>(module,base,out,err,
        "_ZN16CvXMLLoadUtility18LoadGraphicOptionsEv","_ZN9CvGlobals20getGraphicOptionInfoEv",
        graphic_catalog,"_ZNK19CvGraphicOptionInfo10getDefaultEv");
}



extern "C" void x5_pfl_schema_v1(int32_t *counts) {
    counts[0] = NUM_PLAYEROPTION_TYPES;
    counts[1] = NUM_GRAPHICOPTION_TYPES;
}

extern "C" int x5_option_counts_v1(void *module,void *base,int32_t *counts,x5_failure *err) {
    try {
        x5abi::SDKScope sdk;
        auto *gc=symbol<CvGlobals*>(module,base,"gGlobals");
        auto players=symbol<int(*)(const CvGlobals*)>(module,base,"_ZNK9CvGlobals23getNumPlayerOptionInfosEv")(gc);
        auto graphics=symbol<int(*)(const CvGlobals*)>(module,base,"_ZNK9CvGlobals20getNumGraphicOptionsEv")(gc);
        auto &p=symbol<std::vector<CvPlayerOptionInfo*>&(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals19getPlayerOptionInfoEv")(gc);
        auto &g=symbol<std::vector<CvGraphicOptionInfo*>&(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals20getGraphicOptionInfoEv")(gc);
        int32_t schema[2];
        x5_pfl_schema_v1(schema);
        if (players != schema[0] || graphics != schema[1])
            throw std::runtime_error("provider PFL layout differs from its qualified ABI");
        if (players<0 || graphics<0 || size_t(players)!=p.size() || size_t(graphic_catalog)!=g.size())
            throw std::runtime_error("PFL requires loaded and consistent SDK option families");
        counts[0]=players; counts[1]=graphics;
        return 1;
    } catch(const std::exception &e) {std::snprintf(err->text,sizeof(err->text),"%s",e.what());}
      catch(...) {std::snprintf(err->text,sizeof(err->text),"unexpected SDK option counts failure");}
    return 0;
}

namespace {
struct Playables {
    int &human, &ai;
    Playables(void *module,void *base,CvGlobals *gc):
       human(symbol<int&(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals31getNumPlayableCivilizationInfosEv")(gc)),
       ai(symbol<int&(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals33getNumAIPlayableCivilizationInfosEv")(gc)) {}
};
}

extern "C" int x5_finish_pre_menu_v1(void *module,void *base,x5_failure *err) {
    try {
        x5abi::SDKScope sdk;
        Playables count(module,base,symbol<CvGlobals*>(module,base,"gGlobals"));
        count.human=0;
        count.ai=0;
        return 1;
    } catch(const std::exception &e) {std::snprintf(err->text,sizeof(err->text),"%s",e.what());}
      catch(...) {std::snprintf(err->text,sizeof(err->text),"unexpected SDK playable counters teardown failure");}
    return 0;
}

extern "C" int x5_load_pre_menu_v1(void *module,void *base,x5_pre_menu *out,x5_failure *err) {
    *out={};
    try {
        auto *gc=symbol<CvGlobals*>(module,base,"gGlobals");
        auto terrains=symbol<std::vector<CvTerrainInfo*>&(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals14getTerrainInfoEv");
        auto techs=symbol<std::vector<CvTechInfo*>&(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals11getTechInfoEv");
        auto get=symbol<GetType>(module,base,"_ZNK10CvInfoBase7getTypeEv");
        auto text=symbol<TextKey>(module,base,"_ZNK10CvInfoBase14getTextKeyWideEv");
        auto find=symbol<Find>(module,base,"_ZNK9CvGlobals20getInfoTypeForStringEPKcb");
        x5xml::ReadScope scope(x5xml::Contract::PreMenu);
        Playables count(module,base,gc);
        if (count.human || count.ai) throw std::runtime_error("retained SDK playable civilization counters");
        if (!terrains(gc).empty() || !techs(gc).empty())
            throw std::runtime_error("SDK pre-menu Info arrays already populated");
#ifdef X5_RETAINED_XML_LOADER
        x5_load_session_menu(module,base,gc);
#else
        load_family(module,base,"_ZN16CvXMLLoadUtility18LoadPreMenuGlobalsEv");
#endif
        scope.check();
        auto civs=symbol<std::vector<CvCivilizationInfo*>&(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals19getCivilizationInfoEv");
        auto human=symbol<bool(*)(const CvCivilizationInfo*)>(module,base,"_ZNK18CvCivilizationInfo10isPlayableEv");
        auto ai=symbol<bool(*)(const CvCivilizationInfo*)>(module,base,"_ZNK18CvCivilizationInfo12isAIPlayableEv");
        for (auto *civ: civs(gc)) {
            if (!civ) throw std::runtime_error("null SDK civilization");
            out->playable+=human(civ);
            out->ai_playable+=ai(civ);
        }
        if (count.human!=out->playable || count.ai!=out->ai_playable)
            throw std::runtime_error("SDK playable civilization counters disagree with the loaded objects");
        out->terrains=snapshot(terrains(gc),gc,get,text,find);
        out->technologies=snapshot(techs(gc),gc,get,text,find);
        return 1;
    } catch(const std::exception &e) {std::snprintf(err->text,sizeof(err->text),"%s",e.what());}
      catch(...) {std::snprintf(err->text,sizeof(err->text),"unexpected SDK pre-menu failure");}
    x5_free_info_rows_v1(&out->terrains);
    x5_free_info_rows_v1(&out->technologies);
    return 0;
}

extern "C" int x5_build_feature_v1(void *mod,void *base,char *build,char *feature,
                                    const char **technology,int32_t *out,x5_failure *err) {
    try {
        x5abi::SDKScope sdk;
        auto *gc=symbol<CvGlobals*>(mod,base,"gGlobals");
        auto find=symbol<Find>(mod,base,"_ZNK9CvGlobals20getInfoTypeForStringEPKcb");
        auto get=symbol<GetType>(mod,base,"_ZNK10CvInfoBase7getTypeEv");
        auto &builds=symbol<std::vector<CvBuildInfo*>&(*)(CvGlobals*)>(mod,base,"_ZN9CvGlobals12getBuildInfoEv")(gc);
        auto &features=symbol<std::vector<CvFeatureInfo*>&(*)(CvGlobals*)>(mod,base,"_ZN9CvGlobals14getFeatureInfoEv")(gc);
        auto &techs=symbol<std::vector<CvTechInfo*>&(*)(CvGlobals*)>(mod,base,"_ZN9CvGlobals11getTechInfoEv")(gc);
        int b=find(gc,build,true), f=find(gc,feature,true);
        auto match=[&](const auto &list,int index,const char *key) {
            if (index<0 || size_t(index)>=list.size() || !list[index]) return false;
            auto name=get(list[index]); return name && std::strcmp(name,key)==0;
        };
        if (!match(builds,b,build) || !match(features,f,feature))
            throw std::runtime_error("unknown build or feature in the active SDK family");
        auto *item=builds[b];
        using Number=int(*)(const CvBuildInfo*,int);
        const int t=symbol<Number>(mod,base,"_ZNK11CvBuildInfo14getFeatureTechEi")(item,f);
        if (t < -1 || (t>=0 && (size_t(t)>=techs.size() || !techs[t]))) throw std::runtime_error("invalid build feature technology");
        *technology=t<0?nullptr:get(techs[t]);
        out[0]=symbol<Number>(mod,base,"_ZNK11CvBuildInfo14getFeatureTimeEi")(item,f);
        out[1]=symbol<Number>(mod,base,"_ZNK11CvBuildInfo20getFeatureProductionEi")(item,f);
        out[2]=symbol<bool(*)(const CvBuildInfo*,int)>(mod,base,"_ZNK11CvBuildInfo15isFeatureRemoveEi")(item,f);
        return 1;
    } catch(const std::exception &e) {std::snprintf(err->text,sizeof(err->text),"%s",e.what());}
      catch(...) {std::snprintf(err->text,sizeof(err->text),"unexpected SDK build/feature failure");}
    return 0;
}
