// SPDX-License-Identifier: MIT
#pragma once
#include "deal.h"
#ifdef __cplusplus
extern "C" {
#endif
enum { X5_DIPLO_OPEN_CONTACT, X5_DIPLO_OPEN_GREETING, X5_DIPLO_OPEN_TEAM, X5_DIPLO_OPEN_WILLING };
enum { X5_DIPLO_OPEN_CAN_DECLARE, X5_DIPLO_OPEN_AT_WAR };
int x5_diplo_open_active_v1(void*,void*,int32_t*,x5_failure*);
int x5_diplo_open_player_v1(void*,void*,int32_t,void**,x5_failure*);
int x5_diplo_open_player_query_v1(void*,void*,int32_t,void*,int32_t,int32_t*,x5_failure*);
int x5_diplo_open_team_query_v1(void*,void*,int32_t,int32_t,int32_t,int32_t*,x5_failure*);
int x5_diplo_open_trade_v1(void*,void*,void*,int32_t,x5_trade_row_v1,int32_t*,x5_failure*);
int x5_diplo_declare_war_v1(void*,void*,int32_t,x5_failure*);
int x5_diplo_open_type_v1(void*,void*,const char*,int32_t*,x5_failure*);
#ifdef __cplusplus
}
#endif
