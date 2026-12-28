#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif



typedef struct {
  int32_t item, data;
  uint8_t offering, hidden;
} x5_trade_row_v1;

typedef struct {
  int32_t id, turn, first, second;
  const void *first_trades, *second_trades;
} x5_deal_view_v1;
int x5_deal_iter_v1(void *, void *, int32_t, int32_t *, x5_deal_view_v1 *,
                    int32_t *, x5_failure *);
void x5_send_offer_v1(uintptr_t, int32_t, void *, void *);
void x5_send_cancel_v1(uintptr_t, int32_t, int32_t);
int x5_deal_seat_v1(void *, void *, int32_t *, int32_t *, x5_failure *);
int32_t x5_trade_count_v1(void *);
int x5_trade_copy_v1(void *, x5_trade_row_v1 *, int32_t);
int x5_deal_apply_v1(void *, void *, int32_t, int32_t, const x5_trade_row_v1 *,
                     int32_t, const x5_trade_row_v1 *, int32_t, x5_failure *);
int x5_deal_find_v1(void *, void *, int32_t, void **, int32_t *, int32_t *,
                    x5_failure *);
int x5_deal_kill_v1(void *, void *, void *, x5_failure *);
#ifdef __cplusplus
}
#endif
