//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "CvGameAI.h"
#include "CvPlot.h"
#include "hotkey.h"

extern "C" int x5_key_code(void *mod, void *base, const char *token, int *out,
                           x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &s) {
        auto construct =
            s.get<void (*)(CvXMLLoadUtility *)>("_ZN16CvXMLLoadUtilityC1Ev");
        auto destroy =
            s.get<void (*)(CvXMLLoadUtility *)>("_ZN16CvXMLLoadUtilityD1Ev");
        alignas(
            CvXMLLoadUtility) unsigned char storage[sizeof(CvXMLLoadUtility)];
        auto *loader = reinterpret_cast<CvXMLLoadUtility *>(storage);
        construct(loader);
        std::unique_ptr<CvXMLLoadUtility, decltype(destroy)> life(loader,
                                                                  destroy);
        *out = s.get<int (*)(CvXMLLoadUtility *, const char *)>(
            "_ZN16CvXMLLoadUtility12GetHotKeyIntEPKc")(loader, token);
    });
}


extern "C" int x5_action_catalog(void *mod, void *base, int count,
                                  x5_action_info *out, x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &s) {
        using Int = int (*)(const CvActionInfo *);
        using Bool = bool (*)(const CvActionInfo *);
        if (count != s.get<int (*)(CvGlobals *)>(
                         "_ZN9CvGlobals17getNumActionInfosEv")(s.gc))
            throw std::runtime_error("SDK action count changed during post-menu load");
        auto get = s.get<CvActionInfo &(*)(CvGlobals *, int)>(
            "_ZN9CvGlobals13getActionInfoEi");
        auto key = s.get<Int>("_ZNK12CvActionInfo12getHotKeyValEv"),
             altkey = s.get<Int>("_ZNK12CvActionInfo15getHotKeyValAltEv");
        auto pr = s.get<Int>("_ZNK12CvActionInfo17getHotKeyPriorityEv"),
             altpr = s.get<Int>("_ZNK12CvActionInfo20getHotKeyPriorityAltEv");
        auto alt = s.get<Bool>("_ZNK12CvActionInfo9isAltDownEv"),
             shift = s.get<Bool>("_ZNK12CvActionInfo11isShiftDownEv"),
             ctrl = s.get<Bool>("_ZNK12CvActionInfo10isCtrlDownEv");
        auto alt2 = s.get<Bool>("_ZNK12CvActionInfo12isAltDownAltEv"),
             shift2 = s.get<Bool>("_ZNK12CvActionInfo14isShiftDownAltEv"),
             ctrl2 = s.get<Bool>("_ZNK12CvActionInfo13isCtrlDownAltEv");
        auto subtype = s.get<ActionSubTypes (*)(const CvActionInfo *)>("_ZNK12CvActionInfo10getSubTypeEv");
        auto type = s.get<const char *(*)(const CvActionInfo *)>(
            "_ZNK12CvActionInfo7getTypeEv");
        auto original = s.get<Int>("_ZNK12CvActionInfo16getOriginalIndexEv");
        auto order = s.get<Int>("_ZNK12CvActionInfo16getOrderPriorityEv");
        auto visible = s.get<Bool>("_ZNK12CvActionInfo9isVisibleEv");
        for (int i = 0; i < count; ++i) {
            const auto &a = get(s.gc, i);
            auto group = subtype(&a);
            out[i] = {group, original(&a), order(&a), visible(&a),
                      group == ACTIONSUBTYPE_CONTROL, key(&a), pr(&a),
                      altkey(&a), altpr(&a),
                      alt(&a) | shift(&a) << 1 | ctrl(&a) << 2,
                      alt2(&a) | shift2(&a) << 1 | ctrl2(&a) << 2, type(&a)};
        }
    });
}
extern "C" int x5_invoke_action(void *mod, void *base, int index, int execute,
                                void *plot, int visible, int cached, int *allowed, x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &s) {
        auto count = s.get<int (*)(CvGlobals *)>(
            "_ZN9CvGlobals17getNumActionInfosEv")(s.gc);
        if (index < 0 || index >= count)
            throw std::runtime_error("action retired from active SDK");
        auto &game =
            s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
        if (execute) {
            s.get<void (*)(CvGame *, int)>("_ZN6CvGame12handleActionEi")(&game,
                                                                         index);
            return;
        }
        *allowed = s.get<bool (*)(const CvGame *, int, CvPlot *, bool, bool)>(
            "_ZNK6CvGame15canHandleActionEiP6CvPlotbb")(&game, index, static_cast<CvPlot*>(plot),
                                                        visible != 0, cached != 0);
    });
}
