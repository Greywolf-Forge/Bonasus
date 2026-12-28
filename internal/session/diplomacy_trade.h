#include "sdk_wide.h"
// SPDX-License-Identifier: MIT
#pragma once
#include "bridge.h"
#include <stddef.h>

#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    void *owner;
    const x5_wide *label, *heading;
    size_t label_size, heading_size;
    const char *icon;
    int dual, denied, widget, end_war;
} x5_trade_caption;
int x5_trade_caption_v1(void *, void *, void *, int, int, int, int, int,
                        x5_trade_caption *, x5_failure *);
int x5_trade_gold_limit_v1(void *, void *, void *, int, int, int *, x5_failure *);
void x5_trade_caption_drop(void *);
#ifdef __cplusplus
}
#endif
