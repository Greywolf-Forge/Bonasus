//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "setup_traits.h"
#include "CvGameTextMgr.h"
#include "CvInfos.h"
#include "x5_init_core.inc"
#include <memory>

extern "C" int x5_leader_short_traits_v1(void *mod, void *base, int ordinal,
                                        x5_help_result *out, x5_failure *error) {
    return x5world::run(mod, base, error, [&](const x5world::Session &s) {
        auto &leaders = s.infos<CvLeaderHeadInfo>("_ZN9CvGlobals17getLeaderHeadInfoEv");
        if (ordinal < 0 || size_t(ordinal) >= leaders.size() || !leaders[ordinal])
            throw std::runtime_error("invalid SDK leader");
        auto &mgr = s.get<CvGameTextMgr &(*)()>("_ZN13CvGameTextMgr11GetInstanceEv")();
        auto buffer = std::make_unique<CvWStringBuffer>();
        s.get<void (*)(CvGameTextMgr *, CvWStringBuffer &, LeaderHeadTypes)>(
            "_ZN13CvGameTextMgr22parseLeaderShortTraitsER15CvWStringBuffer15LeaderHeadTypes")(
            &mgr, *buffer, static_cast<LeaderHeadTypes>(ordinal));
        const auto *wide = buffer->getCString();
        out->data = reinterpret_cast<const x5_wide *>(wide);
        out->count = std::wcslen(wide);
        out->storage = buffer.release();
    });
}

namespace {
const CvCivilizationInfo *formatCivilization(const x5world::Session &s, CvGameTextMgr &mgr,
                                             CvWStringBuffer &buffer, int civilization, bool dawn) {
#ifdef X5_SCENARIO_OPTION

    const auto &core = s.core();
    if (core.getNumCustomMapOptions() <= X5_SCENARIO_OPTION)
        throw std::runtime_error("SDK scenario option missing before civilization selection");
    auto scenario = s.get<CustomMapOptionTypes (*)(const CvInitCore *, int)>(
        "_ZNK10CvInitCore18getCustomMapOptionEi")(&core, X5_SCENARIO_OPTION);
    if (int(scenario) < 0 || int(scenario) >= NUM_SCENARIO_TYPES)
        throw std::runtime_error("invalid SDK scenario for civilization selection");
#endif
    auto &rows = s.infos<CvCivilizationInfo>("_ZN9CvGlobals19getCivilizationInfoEv");
    if (!rows.at(civilization)) throw std::runtime_error("missing SDK civilization");
    s.get<void (*)(CvGameTextMgr *, CvWStringBuffer &, CivilizationTypes, bool, bool)>(
        "_ZN13CvGameTextMgr13parseCivInfosER15CvWStringBuffer17CivilizationTypesbb")(
        &mgr, buffer, static_cast<CivilizationTypes>(civilization), dawn, false);
    return rows.at(civilization);
}
}




extern "C" int x5_civ_list_label_v1(void *mod, void *base, int civilization,
                                    const x5_wide **name, size_t *count, x5_failure *error) {
    return x5world::run(mod, base, error, [&](const x5world::Session &s) {
        auto &mgr = s.get<CvGameTextMgr &(*)()>("_ZN13CvGameTextMgr11GetInstanceEv")();
        CvWStringBuffer list;
        auto *info = formatCivilization(s, mgr, list, civilization, false);
        const auto *label = s.get<const wchar_t *(*)(const CvInfoBase *, unsigned)>(
            "_ZNK10CvInfoBase14getDescriptionEj")(info, 0);
        if (!label) throw std::runtime_error("missing SDK civilization label");
        *name = reinterpret_cast<const x5_wide *>(label);
        *count = std::wcslen(label);
    });
}


extern "C" int x5_civ_selection_help_v1(void *mod, void *base, int leader, int civilization,
                                       x5_help_result *out, x5_failure *error) {
    return x5world::run(mod, base, error, [&](const x5world::Session &s) {
        auto buffer = std::make_unique<CvWStringBuffer>();
        auto &mgr = s.get<CvGameTextMgr &(*)()>("_ZN13CvGameTextMgr11GetInstanceEv")();
        if (leader >= 0) {
            auto &rows = s.infos<CvLeaderHeadInfo>("_ZN9CvGlobals17getLeaderHeadInfoEv");
            if (!rows.at(leader)) throw std::runtime_error("missing SDK leader");
            s.get<void (*)(CvGameTextMgr *, CvWStringBuffer &, LeaderHeadTypes, CivilizationTypes, bool, bool)>(
                "_ZN13CvGameTextMgr17parseLeaderTraitsER15CvWStringBuffer15LeaderHeadTypes17CivilizationTypesbb")(
                &mgr, *buffer, static_cast<LeaderHeadTypes>(leader), NO_CIVILIZATION, true, false);
        } else {
            formatCivilization(s, mgr, *buffer, civilization, true);
        }
        out->data = reinterpret_cast<const x5_wide *>(buffer->getCString());
        out->count = std::wcslen(buffer->getCString());
        out->storage = buffer.release();
    });
}

extern "C" int x5_leader_menu_art(void *mod, void *base, int ordinal,
                                    const char **out, const char **portrait, x5_failure *error) {
    return x5world::run(mod, base, error, [&](const x5world::Session &s) {
        if (ordinal == -1) {
            *out = s.get<const char *(*)(const CvGlobals *, const char *)>(
                "_ZNK9CvGlobals15getDefineSTRINGEPKc")(s.gc, "LEADERHEAD_RANDOM");
            *portrait = *out;
        } else {
            auto &rows = s.infos<CvLeaderHeadInfo>("_ZN9CvGlobals17getLeaderHeadInfoEv");
            auto *leader = rows.at(ordinal);
            if (!leader) throw std::runtime_error("missing SDK leader");
            *out = leader->getButton();
            auto *art = s.get<const CvArtInfoLeaderhead *(*)(const CvLeaderHeadInfo *)>(
                "_ZNK16CvLeaderHeadInfo10getArtInfoEv")(leader);
            *portrait = art ? s.get<const char *(*)(const CvArtInfoAsset *)>(
                "_ZNK14CvArtInfoAsset6getNIFEv")(art) : "";
        }
    });
}
