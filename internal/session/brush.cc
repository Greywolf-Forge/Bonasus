//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "brush.h"
#include "CvGameAI.h"
#include "CvGameTextMgr.h"
#include <array>
#include <memory>

namespace {
using Rows=std::vector<CvWBData>;
struct Contents {
    std::array<Rows,4> groups;
    std::vector<x5_brush_row> views;
};
}
extern "C" int x5_brush_page_v1(void *module, void *base, int page,x5_brush_data *out,x5_failure *error){
    return x5world::run(module,base,error,[&](const x5world::Session &s){
        auto data=std::make_unique<Contents>();
        auto &g=data->groups;
        auto &m=s.get<CvGameTextMgr&(*)()>("_ZN13CvGameTextMgr11GetInstanceEv")();
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        if(s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game)==NO_PLAYER)
            throw std::runtime_error("WorldBuilder palette requires an active player");
        using One=void(*)(CvGameTextMgr*,Rows&);
        using Flagged=void(*)(CvGameTextMgr*,bool,Rows&);
        switch(page){
        case X5_AS_CITY:s.get<void(*)(CvGameTextMgr*,Rows&,Rows&,Rows&)>("_ZN13CvGameTextMgr16getCityDataForASERSt6vectorI8CvWBDataSaIS1_EES4_S4_")(&m,g[0],g[1],g[2]);break;
        case X5_AS_UNIT:s.get<One>("_ZN13CvGameTextMgr16getUnitDataForASERSt6vectorI8CvWBDataSaIS1_EE")(&m,g[0]);break;
        case X5_AS_IMPROVEMENT:s.get<void(*)(CvGameTextMgr*,Rows&,Rows&)>("_ZN13CvGameTextMgr23getImprovementDataForASERSt6vectorI8CvWBDataSaIS1_EES4_")(&m,g[1],g[0]);break;
        case X5_AS_VISIBILITY:s.get<One>("_ZN13CvGameTextMgr22getVisibilityDataForASERSt6vectorI8CvWBDataSaIS1_EE")(&m,g[0]);break;
        case X5_AS_TECH:s.get<One>("_ZN13CvGameTextMgr16getTechDataForASERSt6vectorI8CvWBDataSaIS1_EE")(&m,g[0]);break;
        case X5_WB_UNIT:s.get<One>("_ZN13CvGameTextMgr16getUnitDataForWBERSt6vectorI8CvWBDataSaIS1_EE")(&m,g[0]);break;
        case X5_WB_PROMOTION:s.get<One>("_ZN13CvGameTextMgr21getPromotionDataForWBERSt6vectorI8CvWBDataSaIS1_EE")(&m,g[0]);break;
        case X5_WB_RELIGION:
        case X5_WB_HOLY_CITY:s.get<Flagged>("_ZN13CvGameTextMgr20getReligionDataForWBEbRSt6vectorI8CvWBDataSaIS1_EE")(&m,page==X5_WB_HOLY_CITY,g[0]);break;
        case X5_WB_CORPORATION:
        case X5_WB_HEADQUARTERS:s.get<Flagged>("_ZN13CvGameTextMgr23getCorporationDataForWBEbRSt6vectorI8CvWBDataSaIS1_EE")(&m,page==X5_WB_HEADQUARTERS,g[0]);break;
        case X5_WB_CITY_BUILDING:
        case X5_WB_BUILDING:s.get<Flagged>("_ZN13CvGameTextMgr20getBuildingDataForWBEbRSt6vectorI8CvWBDataSaIS1_EE")(&m,page==X5_WB_CITY_BUILDING,g[0]);break;
        case X5_WB_TECH:s.get<One>("_ZN13CvGameTextMgr16getTechDataForWBERSt6vectorI8CvWBDataSaIS1_EE")(&m,g[0]);break;
        case X5_WB_IMPROVEMENT:s.get<One>("_ZN13CvGameTextMgr23getImprovementDataForWBERSt6vectorI8CvWBDataSaIS1_EE")(&m,g[0]);break;
        case X5_WB_BONUS:s.get<One>("_ZN13CvGameTextMgr17getBonusDataForWBERSt6vectorI8CvWBDataSaIS1_EE")(&m,g[0]);break;
        case X5_WB_TERRAIN:s.get<void(*)(CvGameTextMgr*,Rows&,Rows&,Rows&,Rows&)>("_ZN13CvGameTextMgr19getTerrainDataForWBERSt6vectorI8CvWBDataSaIS1_EES4_S4_S4_")(&m,g[0],g[1],g[2],g[3]);break;
        case X5_WB_TERRITORY:s.get<One>("_ZN13CvGameTextMgr21getTerritoryDataForWBERSt6vectorI8CvWBDataSaIS1_EE")(&m,g[0]);break;
        default:throw std::runtime_error("unknown WorldBuilder palette producer");
        }
        for(size_t i=0;i<g.size();++i){
            out->counts[i]=g[i].size();
            for(const auto&r:g[i])data->views.push_back({r.m_iId,reinterpret_cast<const x5_wide*>(r.m_strHelp.data()),r.m_strHelp.size(),r.m_strButton.c_str()});
        }
        out->rows=data->views.data();out->owner=data.release();
    });
}
extern "C" void x5_brush_free(void* owner){delete static_cast<Contents*>(owner);}
