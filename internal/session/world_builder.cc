//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "world_builder.h"
#include "CvGameAI.h"
#include "CvMessageControl.h"

extern "C" int x5_builder_sdk_v1(void *module, void *base,int op,int *value,x5_failure *fail){
    return x5world::run(module,base,fail,[&](const x5world::Session &s){
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        switch(op){
        case X5_WB_COLOR_PLOTS:s.get<void(*)(CvGame*)>("_ZN6CvGame18updateColoredPlotsEv")(&game);break;
        case X5_WB_BLOCKADED_PLOTS:s.get<void(*)(CvGame*)>("_ZN6CvGame20updateBlockadedPlotsEv")(&game);break;
        case X5_WB_DEBUG_CACHE:s.get<void(*)(CvGame*)>("_ZN6CvGame20updateDebugModeCacheEv")(&game);break;
        case X5_WB_CAN_OPEN:
            *value=!s.get<bool(*)(const CvGame*)>("_ZNK6CvGame17isGameMultiPlayerEv")(&game)&&s.core().getAdminPassword().empty();
            break;
        case X5_WB_DEBUG_GET:*value=s.get<bool(*)(const CvGame*)>("_ZNK6CvGame11isDebugModeEv")(&game);break;
        case X5_WB_DEBUG_TOGGLE:s.get<void(*)(CvGame*)>("_ZN6CvGame15toggleDebugModeEv")(&game);break;
        case X5_WB_EXIT_MESSAGE:{
            auto id=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
            auto &messages=s.get<CvMessageControl&(*)()>("_ZN16CvMessageControl11getInstanceEv")();
            s.get<void(*)(CvMessageControl*,AdvancedStartActionTypes,PlayerTypes,int,int,int,bool)>(
                "_ZN16CvMessageControl23sendAdvancedStartActionE24AdvancedStartActionTypes11PlayerTypesiiib")
                (&messages,ADVANCEDSTARTACTION_EXIT,id,-1,-1,-1,true);
            break;
        }
        default:throw std::runtime_error("unknown WorldBuilder SDK operation");
        }
    });
}


extern "C" int x5_highlight_plot_v1(void *module, void *base, void **plot, int *at,
                                    float *rgba, x5_failure *fail) {
    return x5world::run(module, base, fail, [&](const x5world::Session &s) {
        const auto &game = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto *next = s.get<CvPlot *(*)(const CvGame *)>("_ZNK6CvGame19getNewHighlightPlotEv")(&game);
        const auto color = s.get<ColorTypes (*)(const CvGame *, CvPlot *)>(
            "_ZNK6CvGame21getPlotHighlightColorEP6CvPlot")(&game, next);
        if (color == NO_COLOR) next = nullptr;
        *plot = next;
        if (!next) return;
        at[0] = s.get<int (*)(const CvPlot *)>("_ZNK6CvPlot4getXEv")(next);
        at[1] = s.get<int (*)(const CvPlot *)>("_ZNK6CvPlot4getYEv")(next);
        const auto &info = s.get<CvColorInfo &(*)(CvGlobals *, ColorTypes)>(
            "_ZN9CvGlobals12getColorInfoE10ColorTypes")(s.gc, color);
        const auto &value = s.get<const NiColorA &(*)(const CvColorInfo *)>(
            "_ZNK11CvColorInfo8getColorEv")(&info);
        rgba[0] = value.r; rgba[1] = value.g; rgba[2] = value.b; rgba[3] = value.a;
    });
}
