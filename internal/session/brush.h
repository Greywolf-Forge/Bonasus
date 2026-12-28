#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
enum x5_brush_page { X5_AS_CITY, X5_AS_UNIT, X5_AS_IMPROVEMENT, X5_AS_VISIBILITY, X5_AS_TECH,
 X5_WB_UNIT, X5_WB_BUILDING, X5_WB_TECH, X5_WB_IMPROVEMENT, X5_WB_BONUS, X5_WB_TERRAIN, X5_WB_TERRITORY,
 X5_WB_PROMOTION, X5_WB_CITY_BUILDING, X5_WB_RELIGION, X5_WB_HOLY_CITY, X5_WB_CORPORATION, X5_WB_HEADQUARTERS };
typedef struct {int id;const x5_wide *help;size_t length;const char *button;} x5_brush_row;
typedef struct {void *owner;const x5_brush_row *rows;size_t counts[4];} x5_brush_data;
int x5_brush_page_v1(void*,void*,int,x5_brush_data*,x5_failure*);
void x5_brush_free(void*);
#ifdef __cplusplus
}
#endif
