#include "sdk_wide.h"
// SPDX-License-Identifier: MIT
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    void *source, *ours, *theirs;
    int32_t who, comment, data, ai_contact, renegotiate, human;
    size_t arguments;
} x5_diplo_front_v1;
typedef struct {
    int32_t kind, number;
    float real;
    const char *narrow;
    const x5_wide *wide;
    size_t size;
} x5_diplo_arg_v1;
int x5_diplo_open_gate_v1(void*,void*,int32_t*,int32_t*,x5_failure*);
int x5_diplo_front_v1_read(void*,void*,int32_t,x5_diplo_front_v1*,x5_failure*);
int x5_diplo_argument_v1(void*,void*,void*,size_t,x5_diplo_arg_v1*,x5_failure*);
int x5_diplo_pending_v1(void*,void*,void*,x5_failure*);
#ifdef __cplusplus
}
#endif
