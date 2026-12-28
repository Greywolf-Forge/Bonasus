#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    void *route;
    int x,y;
} x5_bridge_endpoint;
typedef struct {
    x5_bridge_endpoint own, other;
    int south, display;
} x5_bridge_edge;
typedef struct { void *owner; const x5_bridge_edge *edges; size_t count; } x5_bridge_edges;
int x5_bridge_scan(void*,void*,x5_bridge_edges*,x5_failure*);
void x5_bridge_scan_drop(void*);
void x5_bridges_dirty(uintptr_t);
#ifdef __cplusplus
}
#endif
