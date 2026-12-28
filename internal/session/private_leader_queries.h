#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif

enum {
 X5_PRIVATE_LEADER_NIF,
 X5_PRIVATE_LEADER_KFM,
 X5_PRIVATE_LEADER_NO_SHADER_NIF,
 X5_PRIVATE_LEADER_BACKGROUND_KFM,
 X5_PRIVATE_LEADER_RANDOM_NIF
};
enum {
 X5_PRIVATE_LEADER_MISC_NIF,
 X5_PRIVATE_LEADER_MISC_KFM
};

int x5_private_leader_string(void *, void *, int32_t, int,
 const char **, x5_failure *);
int x5_private_leader_misc_string(void *, void *, const char *, int,
 const char **, x5_failure *);
int x5_private_leader_player(void *, void *, int32_t, int32_t, int32_t *, int32_t *, x5_failure *);
int x5_private_leader_animation_count(void *, void *, int32_t *, x5_failure *);

#ifdef __cplusplus
}
#endif
