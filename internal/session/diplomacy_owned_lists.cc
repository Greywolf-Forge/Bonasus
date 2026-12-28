//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "world_bridge.hpp"
#include "diplomacy_owned_lists.h"
#include "CvPlayerAI.h"
#include "LinkedList.h"

namespace {


struct DiplomacyLists {
    CLinkList<TradeData> inventory_ours, inventory_theirs, offer_ours, offer_theirs;
};
CLinkList<TradeData> *list(void *raw, int32_t slot) {
    if (!raw) return nullptr;
    auto *v=static_cast<DiplomacyLists *>(raw);
    switch (slot) {
    case 0: return &v->inventory_ours;
    case 1: return &v->inventory_theirs;
    case 2: return &v->offer_ours;
    case 3: return &v->offer_theirs;
    default: return nullptr;
    }
}
void clear(DiplomacyLists *v) {


    v->inventory_ours.clear();
    v->inventory_theirs.clear();
    v->offer_ours.clear();
    v->offer_theirs.clear();
}
}

extern "C" int x5_diplo_owned_lists_new_v1(void *mod,void *base,void **out,x5_failure *f) {
    return x5world::run(mod,base,f,[&](const x5world::Session &) {
        *out=new DiplomacyLists;
    });
}
extern "C" void *x5_diplo_owned_list_borrow_v1(void *raw,int32_t slot) { return list(raw,slot); }
extern "C" int x5_diplo_owned_list_append_v1(void *mod,void *base,void *raw,int32_t slot,
    x5_trade_row_v1 row,x5_failure *f) {
    return x5world::run(mod,base,f,[&](const x5world::Session &) {
        auto *to=list(raw,slot);
        if (!to) throw std::runtime_error("invalid owned diplomacy list");
        to->insertAtEnd(TradeData{TradeableItems(row.item),row.data,row.offering!=0,row.hidden!=0});
    });
}
extern "C" int x5_diplo_owned_list_build_v1(void *mod,void *base,void *receiver,int32_t other,
    void *raw,int32_t slot,x5_failure *f) {
    return x5world::run(mod,base,f,[&](const x5world::Session &s) {
        auto *to=list(raw,slot);
        if (!receiver || !to || (slot!=0 && slot!=1))
            throw std::runtime_error("invalid actual diplomacy inventory receiver");


        s.get<void (*)(const CvPlayer *,PlayerTypes,CLinkList<TradeData>&)>(
            "_ZNK8CvPlayer15buildTradeTableE11PlayerTypesR9CLinkListI9TradeDataE")(
            static_cast<CvPlayerAI *>(receiver),PlayerTypes(other),*to);
    });
}
extern "C" void x5_diplo_owned_lists_clear_v1(void *raw) {
    x5abi::SDKScope scope;
    clear(static_cast<DiplomacyLists *>(raw));
}
extern "C" void x5_diplo_owned_lists_close_v1(void *raw) {
    x5abi::SDKScope scope;
    auto *v=static_cast<DiplomacyLists *>(raw);


    clear(v);
    delete v;
}
