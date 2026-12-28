#pragma once
#include <stddef.h>
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    int32_t revision, saved_revision;
    uint32_t checksum, saved_checksum;
} x5_campaign_identity;
int x5_campaign_identity_v1(void *,void *,x5_campaign_identity *,x5_failure *);
int x5_campaign_read_v1(void *,void *,int32_t,int32_t,uintptr_t,x5_failure *);
int x5_campaign_enable_option_v1(void *,void *,int32_t,x5_failure *);
#ifdef __cplusplus
}
#endif
