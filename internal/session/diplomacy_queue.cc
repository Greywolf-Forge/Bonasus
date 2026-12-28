//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "world_bridge.hpp"
#include "diplomacy_queue.h"
#include "CvDiploParameters.h"
#include "CvPlayerAI.h"
#include "CvGameAI.h"
#include <cstring>
#include <cwchar>

namespace {
CvGame &diploGame(const x5world::Session &s) {
    return s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
}
}

extern "C" int x5_diplo_open_gate_v1(void *mod, void *base, int32_t *active,
                                      int32_t *allowed, x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &s) {
        auto &game = diploGame(s);

        *active = s.get<PlayerTypes (*)(const CvGame *)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        *allowed = 0;
        if (s.get<bool (*)(const CvGame *)>("_ZNK6CvGame22getHotPbemBetweenTurnsEv")(&game)) return;
        if (s.get<int (*)(const CvGame *)>("_ZNK6CvGame27countNumHumanGameTurnActiveEv")(&game) <= 0) return;
        *allowed = 1;
    });
}

extern "C" int x5_diplo_front_v1_read(void *mod, void *base, int32_t active,
                                       x5_diplo_front_v1 *out, x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &s) {
        if (active < 0 || active >= s.playerCount()) throw std::runtime_error("diplomacy active player outside SDK");
        auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(active));
        const auto &queue = s.get<const CvDiploQueue &(*)(const CvPlayer *)>("_ZNK8CvPlayer12getDiplomacyB5cxx11Ev")(&player);
        if (queue.empty() || !queue.front()) return;
        auto *source = queue.front();
        if (s.get<bool (*)(const CvDiploParameters *)>("_ZNK17CvDiploParameters16getPendingDeleteEv")(source)) return;
        out->source = source;
        out->human = s.get<bool (*)(const CvDiploParameters *)>("_ZNK17CvDiploParameters13getHumanDiploEv")(source);
        out->who = s.get<PlayerTypes (*)(const CvDiploParameters *)>("_ZNK17CvDiploParameters15getWhoTalkingToEv")(source);
        out->comment = s.get<DiploCommentTypes (*)(const CvDiploParameters *)>("_ZNK17CvDiploParameters15getDiploCommentEv")(source);
        out->data = s.get<int (*)(const CvDiploParameters *)>("_ZNK17CvDiploParameters7getDataEv")(source);
        out->ai_contact = s.get<bool (*)(const CvDiploParameters *)>("_ZNK17CvDiploParameters12getAIContactEv")(source);
        out->renegotiate = s.get<bool (*)(const CvDiploParameters *)>("_ZNK17CvDiploParameters14getRenegotiateEv")(source);
        using Offer = const CLinkList<TradeData> &(*)(const CvDiploParameters *);
        out->ours = const_cast<CLinkList<TradeData> *>(&s.get<Offer>("_ZNK17CvDiploParameters15getOurOfferListEv")(source));
        out->theirs = const_cast<CLinkList<TradeData> *>(&s.get<Offer>("_ZNK17CvDiploParameters17getTheirOfferListEv")(source));
        out->arguments = source->getDiploCommentArgs().size();
    });
}

extern "C" int x5_diplo_argument_v1(void *mod, void *base, void *raw, size_t index,
                                     x5_diplo_arg_v1 *out, x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &) {
        const auto &args = static_cast<const CvDiploParameters *>(raw)->getDiploCommentArgs();
        if (index >= args.size()) throw std::runtime_error("diplomacy argument outside borrowed vector");
        const auto &a = args[index];
        out->kind = a.m_eType;
        switch (a.m_eType) {
        case FVARTYPE_INT: out->number = a.m_iValue; break;
        case FVARTYPE_FLOAT: out->real = a.m_fValue; break;
        case FVARTYPE_STRING:
            out->narrow = a.m_szValue;
            out->size = a.m_szValue ? std::strlen(a.m_szValue) : 0;
            break;
        case FVARTYPE_WSTRING:
            out->wide = reinterpret_cast<const x5_wide *>(a.m_wszValue);
            out->size = a.m_wszValue ? std::wcslen(a.m_wszValue) : 0;
            break;
        default: throw std::runtime_error("unsupported source diplomacy FVariable type");
        }
    });
}

extern "C" int x5_diplo_pending_v1(void *mod, void *base, void *raw, x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &s) {


        s.get<void (*)(CvDiploParameters *, bool)>("_ZN17CvDiploParameters16setPendingDeleteEb")(
            static_cast<CvDiploParameters *>(raw), true);
    });
}
