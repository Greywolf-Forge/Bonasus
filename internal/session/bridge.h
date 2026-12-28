#ifndef X5_SESSION_BRIDGE_H
#define X5_SESSION_BRIDGE_H
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct x5_globals x5_globals;
typedef struct { char text[512]; } x5_failure;

x5_globals *x5_globals_bind_v1(void *module, void *base, uintptr_t services, const char *assets, const char *cache, x5_failure *err);
int x5_globals_init_v1(x5_globals *, x5_failure *);
int x5_globals_turn_v1(x5_globals *, int32_t *, x5_failure *);
void x5_globals_uninit_v1(x5_globals *);
void x5_globals_clear_info_v1(x5_globals *, const char *witness);
void x5_globals_detach_v1(x5_globals *);
int x5_host_globals(uintptr_t services, int opening);
int x5_app_event_v1(void *module,void *base,int closing,x5_failure *);
int x5_app_frame_update(void *module,void *base,float seconds,x5_failure *);
#ifdef __cplusplus
}
#endif

#endif
