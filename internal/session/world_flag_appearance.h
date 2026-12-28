#pragma once
#include "flag.h"
#ifdef __cplusplus
extern "C" {
#endif
enum {
 X5_FLAG_APPEARANCE_PALETTE,
 X5_FLAG_APPEARANCE_WHITE,
 X5_FLAG_APPEARANCE_WHITE_COLOR,
 X5_FLAG_APPEARANCE_PRIMARY,
 X5_FLAG_APPEARANCE_SECONDARY
};
int x5_flag_appearance_scalar(void *, void *, int32_t, int, int32_t, int32_t *, x5_failure *);
int x5_flag_appearance_color_lane(void *, void *, int32_t, int, float *, x5_failure *);
int x5_flag_appearance_decal(void *, void *, int32_t, x5_flag_palette *, x5_failure *);
#ifdef __cplusplus
}
#endif
