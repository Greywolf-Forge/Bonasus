// SPDX-License-Identifier: MIT
#pragma once
#include "world_bridge.hpp"
#include "entity_audio_queries.h"
#include "CvMap.h"
#include "CvPlot.h"
#include "CvInfos.h"

namespace x5world {



inline x5_footstep_result readFootstep(const Session& s, float x, float y, int tag) {
    const auto count=s.get<int&(*)(CvGlobals*)>("_ZN9CvGlobals24getNumFootstepAudioTypesEv")(s.gc);
    if (tag<0 || tag>=count) throw std::runtime_error("entity Footstep index outside current SDK catalog");
    auto& map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
    auto* plot=s.get<CvPlot*(*)(CvMap*,float,float)>("_ZN5CvMap11pointToPlotEff")(&map,x,y);
    x5_footstep_result result{};
    result.script=plot?s.get<int(*)(const CvPlot*,int)>("_ZNK6CvPlot29get3DAudioScriptFootstepIndexEi")(plot,tag):-1;
    if (!plot || result.script!=-1) return result;
    result.on_map=1;
    const auto xy=s.plots();
    result.x=xy.x(plot);
    result.y=xy.y(plot);
    const auto name=[&](const CvInfoBase* info) {
        if (!info) throw std::runtime_error("missing SDK footstep plot info");
        const auto* key=s.get<const char*(*)(const CvInfoBase*)>("_ZNK10CvInfoBase7getTypeEv")(info);
        if (!key || !*key) throw std::runtime_error("unnamed SDK footstep plot info");
        return key;
    };
    const auto tile=s.get<TerrainTypes(*)(const CvPlot*)>("_ZNK6CvPlot14getTerrainTypeEv")(plot);
    const auto feature=s.get<FeatureTypes(*)(const CvPlot*)>("_ZNK6CvPlot14getFeatureTypeEv")(plot);
    if (tile!=NO_TERRAIN) result.terrain=name(s.infos<CvTerrainInfo>("_ZN9CvGlobals14getTerrainInfoEv").at(tile));
    if (feature!=NO_FEATURE) result.feature=name(s.infos<CvFeatureInfo>("_ZN9CvGlobals14getFeatureInfoEv").at(feature));
    return result;
}
}
