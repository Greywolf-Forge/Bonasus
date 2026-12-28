//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "widget_help.h"
#include "CvDLLWidgetData.h"
#include "CvGameTextMgr.h"
#include "CvPopupInfo.h"
#include <memory>

extern "C" int x5_help_dirty_bit(void) { return Help_DIRTY_BIT; }
extern "C" int x5_screen_help_v2(void *mod, void *base, int widget, int kind, int a, int b, int flag,
                                 void *plot, void *city, x5_help_result *out, x5_failure *e) {
    return x5world::run(mod, base, e, [&](const x5world::Session &s) {
        auto text = std::make_unique<CvWStringBuffer>();
        if (widget) {
            CvWidgetDataStruct data{a, b, flag != 0, static_cast<WidgetTypes>(kind)};
            auto &widgets = s.get<CvDLLWidgetData &(*)()>("_ZN15CvDLLWidgetData11getInstanceEv")();
            s.get<void (*)(CvDLLWidgetData *, CvWStringBuffer &, CvWidgetDataStruct &)>(
                "_ZN15CvDLLWidgetData9parseHelpER15CvWStringBufferR18CvWidgetDataStruct")(&widgets, *text,
                                                                                          data);
        } else {
            auto &mgr = s.get<CvGameTextMgr &(*)()>("_ZN13CvGameTextMgr11GetInstanceEv")();
            s.get<void (*)(CvGameTextMgr *, CvPlot *, CvCity *, CvPlot *, bool, CvWStringBuffer &)>(
                "_ZN13CvGameTextMgr11getPlotHelpEP6CvPlotP6CvCityS1_bR15CvWStringBuffer")(
                &mgr, static_cast<CvPlot *>(plot), static_cast<CvCity *>(city), nullptr, flag != 0, *text);
        }
        auto *wide = text->getCString();
        out->data = reinterpret_cast<const x5_wide *>(wide);
        out->count = std::wcslen(wide);
        out->storage = text.release();
    });
}
extern "C" void x5_screen_help_free(void *v) { delete static_cast<CvWStringBuffer *>(v); }

extern "C" int x5_minimized_popup_help_v1(void *mod, void *base, void *info,
                                         const x5_help_result *head, x5_failure *e) {
    return x5world::run(mod, base, e, [&](const x5world::Session &s) {
        if (!info || !head || !head->storage)
            throw std::runtime_error("missing borrowed minimized popup help owner");


        CvWString copy(static_cast<CvWStringBuffer *>(head->storage)->getCString());
        auto &mgr = s.get<CvGameTextMgr &(*)()>("_ZN13CvGameTextMgr11GetInstanceEv")();
        s.get<void (*)(CvGameTextMgr *, CvWString &, const CvPopupInfo &)>(
            "_ZN13CvGameTextMgr20setMinimizePopupHelpER9CvWStringRK11CvPopupInfo")(
            &mgr, copy, *static_cast<const CvPopupInfo *>(info));
    });
}
