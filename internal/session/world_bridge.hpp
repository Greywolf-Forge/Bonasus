#pragma once
#include "coordinates.hpp"
#include "CvInitCore.h"
#include "../gamecore/environment.hpp"
#include <cstdio>
class CvMap;
namespace x5world {
using x5info::symbol;
struct Session {
    void *module;
    void *base;
    CvGlobals *gc;
    Session(void *mod,void *origin):module(mod),base(origin),gc(symbol<CvGlobals*>(mod,origin,"gGlobals")) {}
    CoordinateReaders<CvPlot> plots() const { return plotCoordinates(module,base); }
    CoordinateReaders<CvUnit> units() const { return unitCoordinates(module,base); }
    int gameOptionCount() const {
#ifdef X5_AND1091
        return get<int(*)(CvGlobals*)>("_ZN9CvGlobals21getNumGameOptionInfosEv")(gc);
#else
        return NUM_GAMEOPTION_TYPES;
#endif
    }
    int playerCount() const { return get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(gc); }
    template<class T> T get(const char *name) const {return symbol<T>(module,base,name);}


#ifdef X5_AND1091
    bool wrapsX(CvMap &map) const { return get<bool (*)(const CvMap *)>("_ZNK5CvMap7isWrapXEv")(&map); }
    bool wrapsY(CvMap &map) const { return get<bool (*)(const CvMap *)>("_ZNK5CvMap7isWrapYEv")(&map); }
    bool wraps(CvMap &map) const { return get<bool (*)(const CvMap *)>("_ZNK5CvMap6isWrapEv")(&map); }
    auto floatDefines() const {
        auto read = get<float (*)(const CvGlobals *, const char *, float)>("_ZNK9CvGlobals14getDefineFLOATEPKcf");
        return [read, globals = gc](const char *key) { return read(globals, key, 0.0f); };
    }
#else
    bool wrapsX(CvMap &map) const { return get<bool (*)(CvMap *)>("_ZN5CvMap7isWrapXEv")(&map); }
    bool wrapsY(CvMap &map) const { return get<bool (*)(CvMap *)>("_ZN5CvMap7isWrapYEv")(&map); }
    bool wraps(CvMap &map) const { return get<bool (*)(CvMap *)>("_ZN5CvMap6isWrapEv")(&map); }
    auto floatDefines() const {
        auto read = get<float (*)(const CvGlobals *, const char *)>("_ZNK9CvGlobals14getDefineFLOATEPKc");
        return [read, globals = gc](const char *key) { return read(globals, key); };
    }
#endif
    float floatDefine(const char *key) const { return floatDefines()(key); }
    template<class T> auto& infos(const char *name) const {return get<std::vector<T*>&(*)(CvGlobals*)>(name)(gc);}
    CvInitCore& core(const char *name="_ZN9CvGlobals11getInitCoreEv") const {return get<CvInitCore&(*)(CvGlobals*)>(name)(gc);}
};
template<class F> int run(void *mod,void *base,x5_failure *err,F op) {
    try { x5abi::SDKScope scope; Session session(mod,base);op(session);return 1; }
    catch(const std::exception& e){std::snprintf(err->text,sizeof(err->text),"%s",e.what());}
    catch(...){std::snprintf(err->text,sizeof(err->text),"unknown SDK InitCore setup failure");}
    return 0;
}
}
