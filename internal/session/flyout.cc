//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "flyout.h"
#include "CvGameAI.h"
#include "CvPlot.h"
#include "CvStructs.h"

namespace { using Rows=std::vector<CvFlyoutMenuData>; }

extern "C" int x5_flyout_open_v1(void* mod,void* base,void* plot,void** out,size_t* count,x5_failure* fail) {
    return x5world::run(mod,base,fail,[&](const x5world::Session& s){
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto rows=std::make_unique<Rows>();
        s.get<void(*)(const CvGame*,const CvPlot*,Rows&)>("_ZNK6CvGame15startFlyoutMenuEPK6CvPlotRSt6vectorI16CvFlyoutMenuDataSaIS4_EE")(&game,static_cast<CvPlot*>(plot),*rows);
        *count=rows->size();
        *out=rows.release();
    });
}
extern "C" int x5_flyout_row_v1(void* data,size_t i,x5_flyout_row* out) {
    auto& rows=*static_cast<Rows*>(data);
    if(i>=rows.size())return 0;
    const auto& row=rows[i];
    out->text=reinterpret_cast<const x5_wide*>(row.m_strTitle.c_str());
    out->length=row.m_strTitle.size();
    out->marker=row.m_eFlyout==NO_FLYOUT;
    return 1;
}
extern "C" int x5_flyout_apply_v1(void* mod,void* base,void* data,size_t i,x5_failure* fail) {
    return x5world::run(mod,base,fail,[&](const x5world::Session& s){
        auto& rows=*static_cast<Rows*>(data);
        if (i>=rows.size() || rows[i].m_eFlyout==NO_FLYOUT)
            throw std::runtime_error("flyout item is not an SDK action");
        auto& game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        s.get<void(*)(CvGame*,const CvFlyoutMenuData&)>("_ZN6CvGame15applyFlyoutMenuERK16CvFlyoutMenuData")(&game,rows[i]);
    });
}
extern "C" void x5_flyout_drop(void* data) {delete static_cast<Rows*>(data);}
