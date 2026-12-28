// SPDX-License-Identifier: MIT
#pragma once
#include "deal.h"
#ifdef __cplusplus
extern "C" {
#endif
int x5_diplo_owned_lists_new_v1(void*,void*,void**,x5_failure*);
void *x5_diplo_owned_list_borrow_v1(void*,int32_t);
int x5_diplo_owned_list_append_v1(void*,void*,void*,int32_t,x5_trade_row_v1,x5_failure*);
int x5_diplo_owned_list_build_v1(void*,void*,void*,int32_t,void*,int32_t,x5_failure*);
void x5_diplo_owned_lists_clear_v1(void*);
void x5_diplo_owned_lists_close_v1(void*);
#ifdef __cplusplus
}
#endif
