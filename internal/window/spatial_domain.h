// SPDX-License-Identifier: MIT
#pragma once
#include "window.h"
#ifdef __cplusplus
extern "C" {
#endif

enum {
    X5_SOURCE_DISPLAY_PROFILE_DEFAULT = 0,
    X5_SOURCE_DISPLAY_PROFILE_MIX = 1,
    X5_SOURCE_DISPLAY_PROFILE_MIX_SRC_ALPHA_ADD = 2,
    X5_SOURCE_DISPLAY_PROFILE_MIX_TYPED_ADD = 3
};
int x5_source_display_target_configure(x5_window*,void *viewport,int enabled,x5_win_error*);
int x5_source_display_target_validate(x5_window*,void *viewport,int expected,x5_win_error*);
int x5_source_display_target_borrow(x5_window*,void *target,uint64_t *identity,int *domain,x5_win_error*);
int x5_source_display_instance_validate(x5_window*,void *instance,void *target,int expected,int pending,x5_win_error*);

int x5_source_display_target_configure_profile(x5_window*,void *viewport,int profile,x5_win_error*);
int x5_source_display_target_validate_profile(x5_window*,void *viewport,int expected_profile,x5_win_error*);
int x5_source_display_target_borrow_profile(x5_window*,void *target,uint64_t *identity,int *profile,x5_win_error*);
int x5_source_display_instance_validate_profile(x5_window*,void *instance,void *target,int expected_profile,int pending,x5_win_error*);

int x5_source_display_target_request_unorm8(x5_window*,void *target,int enabled,x5_win_error*);
int x5_source_display_target_unorm8_effective(x5_window*,void *target,int *effective,x5_win_error*);
#ifdef __cplusplus
}
#endif
