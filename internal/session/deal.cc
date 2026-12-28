//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "deal.h"
#include "CvDeal.h"
#include "CvGameAI.h"
#include "LinkedList.h"

namespace {
using List = CLinkList<TradeData>;
CvGame &gameForDeal(const x5world::Session &s) {
  return s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
}

void unpack(List &list, const x5_trade_row_v1 *rows, int32_t n) {
  for (int32_t i = 0; i < n; ++i) {
    const auto &r = rows[i];
    list.insertAtEnd(TradeData{TradeableItems(r.item), r.data, r.offering != 0,
                               r.hidden != 0});
  }
}
}

extern "C" int x5_deal_seat_v1(void *mod, void *base, int32_t *active,
                               int32_t *count, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    if (count)
      *count = s.playerCount();
    *active = s.get<PlayerTypes (*)(const CvGame *)>(
        "_ZNK6CvGame15getActivePlayerEv")(&gameForDeal(s));
  });
}

extern "C" int32_t x5_trade_count_v1(void *raw) {
  return raw ? static_cast<List *>(raw)->getLength() : 0;
}

extern "C" int x5_trade_copy_v1(void *raw, x5_trade_row_v1 *rows, int32_t n) {
  if (!raw)
    return n == 0;
  auto &list = *static_cast<List *>(raw);
  auto *node = list.head();
  for (int32_t i = 0; i < n; ++i) {
    if (!node)
      return 0;
    const auto &t = node->m_data;
    rows[i] = {int32_t(t.m_eItemType), t.m_iData, uint8_t(t.m_bOffering),
               uint8_t(t.m_bHidden)};
    node = list.next(node);
  }
  return node == nullptr;
}

extern "C" int x5_deal_apply_v1(void *mod, void *base, int32_t first,
                                int32_t second, const x5_trade_row_v1 *ours,
                                int32_t n, const x5_trade_row_v1 *theirs,
                                int32_t m, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    List a, b;
    unpack(a, ours, n);
    unpack(b, theirs, m);
    s.get<void (*)(CvGame *, PlayerTypes, PlayerTypes, List *, List *, bool)>(
        "_ZN6CvGame13implementDealE11PlayerTypesS0_P9CLinkListI9TradeDataES4_"
        "b")(&gameForDeal(s), PlayerTypes(first), PlayerTypes(second), &a, &b,
             false);
  });
}

extern "C" int x5_deal_find_v1(void *mod, void *base, int32_t id,
                               void **borrowed, int32_t *first, int32_t *second,
                               x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto *deal = s.get<CvDeal *(*)(CvGame *, int)>("_ZN6CvGame7getDealEi")(
        &gameForDeal(s), id);
    *borrowed = deal;
    if (deal) {
      *first = s.get<PlayerTypes (*)(const CvDeal *)>(
          "_ZNK6CvDeal14getFirstPlayerEv")(deal);
      *second = s.get<PlayerTypes (*)(const CvDeal *)>(
          "_ZNK6CvDeal15getSecondPlayerEv")(deal);
    }
  });
}

extern "C" int x5_deal_kill_v1(void *mod, void *base, void *borrowed,
                               x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    s.get<void (*)(CvDeal *, bool)>("_ZN6CvDeal4killEb")(
        static_cast<CvDeal *>(borrowed), true);
  });
}

extern "C" int x5_deal_iter_v1(void *mod, void *base, int32_t start,
                               int32_t *index, x5_deal_view_v1 *out,
                               int32_t *found, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    using Step = CvDeal *(*)(CvGame *, int *, bool);
    auto step = s.get<Step>(start ? "_ZN6CvGame9firstDealEPib"
                                  : "_ZN6CvGame8nextDealEPib");
    auto *deal = step(&gameForDeal(s), index, false);
    *found = deal != nullptr;
    if (!deal)
      return;
    using Field = int (*)(const CvDeal *);
    using Player = PlayerTypes (*)(const CvDeal *);
    using Trades = const List *(*)(const CvDeal *);
    out->id = s.get<Field>("_ZNK6CvDeal5getIDEv")(deal);
    out->turn = s.get<Field>("_ZNK6CvDeal18getInitialGameTurnEv")(deal);
    out->first = s.get<Player>("_ZNK6CvDeal14getFirstPlayerEv")(deal);
    out->second = s.get<Player>("_ZNK6CvDeal15getSecondPlayerEv")(deal);
    out->first_trades = s.get<Trades>("_ZNK6CvDeal14getFirstTradesEv")(deal);
    out->second_trades = s.get<Trades>("_ZNK6CvDeal15getSecondTradesEv")(deal);
  });
}
