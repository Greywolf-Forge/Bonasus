//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "deal.h"
#include "diplomacy_trade.h"
#include "CvPlayerAI.h"
#include "CvDeal.h"
#include "LinkedList.h"
#include <memory>

namespace { using Rows = CLinkList<TradeData>; }

extern "C" int x5_trade_update_v1(void *mod, void *base, void *player, int other,
                                  void *inventory, void *ours, void *theirs, x5_failure *f) {
    return x5world::run(mod,base,f,[&](const x5world::Session &s) {
        s.get<void (*)(const CvPlayer*,PlayerTypes,Rows&,const Rows&,const Rows&)>(
            "_ZNK8CvPlayer15updateTradeListE11PlayerTypesR9CLinkListI9TradeDataERKS3_S6_")(
                static_cast<CvPlayerAI*>(player),PlayerTypes(other),*static_cast<Rows*>(inventory),
                *static_cast<Rows*>(ours),*static_cast<Rows*>(theirs));
    });
}
extern "C" int x5_trade_consider_v1(void *mod, void *base, void *ai, int active,
    void *humanList, void *aiList, int *out, x5_failure *f) {
    return x5world::run(mod,base,f,[&](const x5world::Session &s) {
        *out=s.get<bool (*)(const CvPlayerAI*,PlayerTypes,const Rows*,const Rows*,int)>(
            "_ZNK10CvPlayerAI16AI_considerOfferE11PlayerTypesPK9CLinkListI9TradeDataES5_i")(
                static_cast<CvPlayerAI*>(ai),PlayerTypes(active),static_cast<Rows*>(humanList),
                static_cast<Rows*>(aiList),1);
    });
}
extern "C" int x5_trade_counter_v1(void *mod, void *base, void *ai, int active,
    void *humanList, void *aiList, void *humanItems, void *aiItems,
    void *humanExtra, void *aiExtra, int *out, x5_failure *f) {
    return x5world::run(mod,base,f,[&](const x5world::Session &s) {
        *out=s.get<bool (*)(const CvPlayerAI*,PlayerTypes,const Rows*,const Rows*,Rows*,Rows*,Rows*,Rows*)>(
            "_ZNK10CvPlayerAI17AI_counterProposeE11PlayerTypesPK9CLinkListI9TradeDataES5_PS3_S6_S6_S6_")(
                static_cast<CvPlayerAI*>(ai),PlayerTypes(active),static_cast<Rows*>(humanList),
                static_cast<Rows*>(aiList),static_cast<Rows*>(humanItems),static_cast<Rows*>(aiItems),
                static_cast<Rows*>(humanExtra),static_cast<Rows*>(aiExtra));
    });
}
namespace {
struct TradeCaption {
    CvWString label, heading;
    CvString icon;
};
}

extern "C" int x5_trade_caption_v1(void *mod, void *base, void *receiver, int other,
                                  int item, int data, int offer, int current,
                                  x5_trade_caption *out, x5_failure *f) {
    return x5world::run(mod, base, f, [&](const x5world::Session &s) {
        if (!receiver) throw std::runtime_error("missing SDK trade caption receiver");
        const CvPlayer *player = static_cast<CvPlayerAI *>(receiver);
        const auto rival = PlayerTypes(other);
        const TradeData row{TradeableItems(item), data, offer != 0, false};
        auto text = std::make_unique<TradeCaption>();
        if (!s.get<bool (*)(const CvPlayer *, PlayerTypes, bool, bool, const TradeData &, CvWString &, CvString &)>(
                "_ZNK8CvPlayer18getItemTradeStringE11PlayerTypesbbRK9TradeDataR9CvWStringR8CvString")(
                player, rival, offer != 0, current != 0, row, text->label, text->icon))
            throw std::runtime_error("SDK rejected trade caption");
        if (!offer) {
            CvString unused;
            s.get<bool (*)(const CvPlayer *, PlayerTypes, TradeableItems, CvWString &, CvString &)>(
                "_ZNK8CvPlayer21getHeadingTradeStringE11PlayerTypes14TradeableItemsR9CvWStringR8CvString")(
                player, rival, row.m_eItemType, text->heading, unused);
            out->denied = s.get<DenialTypes (*)(const CvPlayer *, PlayerTypes, TradeData)>(
                "_ZNK8CvPlayer14getTradeDenialE11PlayerTypes9TradeData")(player, rival, row) != NO_DENIAL;
        }
        out->dual = s.get<bool (*)(TradeableItems, bool)>("_ZN6CvDeal6isDualE14TradeableItemsb")(row.m_eItemType, false);
        out->end_war = s.get<bool (*)(TradeableItems)>("_ZN6CvDeal8isEndWarE14TradeableItems")(row.m_eItemType);
        out->widget = WIDGET_TRADE_ITEM;
        out->label = reinterpret_cast<const x5_wide *>(text->label.c_str());
        out->label_size = text->label.size();
        out->heading = reinterpret_cast<const x5_wide *>(text->heading.c_str());
        out->heading_size = text->heading.size();
        out->icon = text->icon.c_str();
        out->owner = text.release();
    });
}

extern "C" void x5_trade_caption_drop(void *owner) { delete static_cast<TradeCaption *>(owner); }



extern "C" int x5_trade_gold_limit_v1(void *mod, void *base, void *giver, int other, int item,
                                     int *out, x5_failure *f) {
    return x5world::run(mod, base, f, [&](const x5world::Session &s) {
        if (!giver || !out) throw std::runtime_error("missing SDK trade gold query");
        const char *entry;
        switch (TradeableItems(item)) {
        case TRADE_GOLD:
            entry = "_ZNK10CvPlayerAI15AI_maxGoldTradeE11PlayerTypes";
            break;
        case TRADE_GOLD_PER_TURN:
            entry = "_ZNK10CvPlayerAI22AI_maxGoldPerTurnTradeE11PlayerTypes";
            break;
        default:
            throw std::runtime_error("expected a gold trade");
        }
        *out = s.get<int (*)(const CvPlayerAI *, PlayerTypes)>(entry)(
            static_cast<CvPlayerAI *>(giver), PlayerTypes(other));
    });
}

extern "C" int x5_trade_peace_v1() { return TRADE_PEACE_TREATY; }
extern "C" int x5_trade_resource_v1() { return TRADE_RESOURCES; }
extern "C" int x5_trade_gold_v1() { return TRADE_GOLD; }
extern "C" int x5_trade_per_turn_v1() { return TRADE_GOLD_PER_TURN; }
extern "C" int x5_trade_mark_v1(void *raw,int index) {
    auto *rows=static_cast<Rows*>(raw);
    auto *node=rows->head();
    while(node && index-->0) node=rows->next(node);
    if (!node) return 0;
    node->m_data.m_bOffering=true;
    return 1;
}
