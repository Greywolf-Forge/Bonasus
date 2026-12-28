//go:build bts319 && linux && amd64 && cgo

#include "saved_map.h"
#include "world_bridge.hpp"
#include "save_input.hpp"
#include "finders.h"
#include "CvMap.h"
#ifdef X5_SDK_SAVE_SCHEMA
#include "save/x5_saved_map.inc"
#endif
using namespace x5world;

extern "C" int x5_saved_map_schema_v1(void *module,void *base,x5_map_schema *out,x5_failure *err) {
    return run(module,base,err,[&](const Session& s) {
        const int world=s.core().getWorldSize();
        const auto &worlds=s.infos<CvWorldInfo>("_ZN9CvGlobals12getWorldInfoEv");
        if(world<0 || size_t(world)>=worlds.size() || !worlds[world]) throw std::runtime_error("saved world size outside active SDK Info family");
        out->players=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
        out->teams=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals12getMAX_TEAMSEv")(s.gc);
        out->yields=NUM_YIELD_TYPES;
        out->unit_ais=NUM_UNITAI_TYPES;
        out->directions=NUM_DIRECTION_TYPES;
        out->free_mask=FLTA_INDEX_MASK;
        out->builds=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals16getNumBuildInfosEv")(s.gc);
        out->cultures=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals23getNumCultureLevelInfosEv")(s.gc);
        out->invisibles=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals20getNumInvisibleInfosEv")(s.gc);
        out->bonuses=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals16getNumBonusInfosEv")(s.gc);
        out->improvements=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals22getNumImprovementInfosEv")(s.gc);
#ifdef X5_SDK_SAVE_SCHEMA
        saved_map_fields(out,s);
#endif
    });
}

extern "C" int x5_read_saved_map_v1(void *module,void *base,uintptr_t token,int32_t *owned,x5_failure *err) {
    return run(module,base,err,[&](const Session& sdk){
        auto &map=sdk.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(sdk.gc);
        if(sdk.core().getType()!=GAME_SP_LOAD || sdk.get<int(*)(const CvMap*)>("_ZNK5CvMap8numPlotsEv")(&map)!=0)
            throw std::runtime_error("saved map requires an empty SDK map in its active load session");
        auto *utility=sdk.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(sdk.gc);
        x5_finders_attach(utility->getFAStarIFace(),module,base);
        x5save::Input input(token);
        sdk.get<void(*)(CvMap*,FDataStreamBase*)>("_ZN5CvMap4readEP15FDataStreamBase")(&map,&input);
        *owned=sdk.get<int(*)(CvMap*)>("_ZN5CvMap13getOwnedPlotsEv")(&map);
    });
}
