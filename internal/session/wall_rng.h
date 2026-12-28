#pragma once
#include "basic.h"
#ifdef __cplusplus
extern "C" {
#endif
void *x5_city_rng_new(void *, void *, x5_failure *);
int x5_city_rng_draw(void *, unsigned short, unsigned short *, x5_failure *);
void x5_city_rng_drop(void *);
#ifdef __cplusplus
}
#endif
