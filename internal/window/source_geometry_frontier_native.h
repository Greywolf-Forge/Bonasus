// SPDX-License-Identifier: MIT
#pragma once
#include "window.h"

#ifdef __cplusplus
extern "C" {
#endif


enum { X5_GEOMETRY_FRONTIER_INSTANCES = 64, X5_GEOMETRY_FRONTIER_DRAWS = 8 };
typedef struct {
    int64_t command_index, draw_index, surface_index;
    uint64_t framebuffer, pipeline, pipeline_driver, shader, uniform_set, uniform_set_driver;
    uint32_t color_pass_flags, indirect, instance_count, repeat, color_pass;
} x5_geometry_frontier_draw_v1;
typedef struct {
    uint64_t instance, object_id;
    uint32_t status;
    uint32_t cull_seen, cull_admitted;
    char *reason;
    size_t reason_bytes, draw_count;
    x5_geometry_frontier_draw_v1 draws[X5_GEOMETRY_FRONTIER_DRAWS];
} x5_geometry_frontier_instance_v1;
typedef struct {
    uint32_t called, armed, known, complete;
    uint32_t cull_complete, renderer_complete, camera_closed, viewport_closed, physical_recording_only;
    uint64_t window, consumer_viewport, consumer_render_target, camera, scenario;
    uint64_t raster_frame, render_pass;
    int64_t token, recording_serial, command_frame;
    uint32_t visible_layers;
    char *message;
    size_t message_bytes, instance_count;
    x5_geometry_frontier_instance_v1 *instances;
} x5_geometry_frontier_v1;



int x5_source_geometry_frontier_arm_v1(x5_window *, int64_t token, uint64_t viewport,
    void *camera, const uint64_t *objects, size_t count,
    x5_geometry_frontier_v1 *, x5_win_error *);
int x5_source_geometry_frontier_query_v1(x5_window *, int64_t token, uint64_t viewport,
    uint64_t camera, x5_geometry_frontier_v1 *, x5_win_error *);
void x5_source_geometry_frontier_dispose(x5_geometry_frontier_v1 *);

#ifdef __cplusplus
}
#endif
