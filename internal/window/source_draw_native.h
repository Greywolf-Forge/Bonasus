// SPDX-License-Identifier: MIT
#pragma once
#include "window.h"
#include "source_renderer_frame_native.h"
#include "unit_mesh.h"

#ifdef __cplusplus
extern "C" {
#endif

int x5_world_output_begin(x5_window *);
void x5_world_output_end(x5_window *);
int x5_water_group_observation_begin(x5_window *);
void x5_water_group_observation_end(x5_window *);


typedef struct {
    uint64_t object_id;
    uint64_t material_id;
    uint32_t stencil[11];
} x5_source_draw_instance_v1;

typedef struct {
    uint64_t occurrence;
    uint32_t kind;
    uint32_t source_camera;
    uint32_t first_instance;
    uint32_t instance_count;
    float view[12];
    float projection[16];
    int32_t viewport[4];
    uint32_t orthogonal;
    uint32_t clear_mask;
    float clear_depth;
    uint32_t clear_stencil;
} x5_source_draw_operation_v1;


int x5_source_stencil_state_v1(x5_window *, int operation, uint32_t state,
    uint32_t value, uint32_t observed[3], int *accepted, x5_win_error *);


int x5_source_draw_material_rid_v1(x5_window *, x5_unit_mesh *, void *instance,
    void *material, uint64_t *rid, x5_win_error *);

int x5_source_draw_material_snapshot_v3(x5_window *, uint64_t object_id,
    void *source_material, int isolated, uint64_t candidate_id, uint64_t *snapshot_id, uint64_t *materials_created, x5_win_error *);

int x5_source_draw_sequence_v1(x5_window *, void *viewport,
    const x5_source_draw_operation_v1 *, size_t operation_count,
    const x5_source_draw_instance_v1 *, size_t instance_count,
    int *accepted, x5_win_error *);


int x5_source_draw_group_sequence_v1(x5_window *, uint64_t group,
    const x5_source_draw_operation_v1 *, size_t operation_count,
    const x5_source_draw_instance_v1 *, size_t instance_count,
    int *accepted, x5_win_error *);


enum { X5_SOURCE_PROVENANCE_FORWARD_RD = 1, X5_SOURCE_FORMAT_RD_DATA = 1 };
typedef struct {
    int known;
    uint32_t backend;
    uint64_t context;
    uint64_t owner;
    int64_t generation;
    int64_t scope_token;
    uint64_t command_owner;
    int64_t command_frame;
    int64_t command_index;
    uint64_t texture;
    uint64_t view;
    uint64_t rd_texture;
    uint64_t tracker;
    uint32_t mip;
    uint32_t layer;
    uint64_t window_viewport;
    uint32_t format;
    uint32_t format_namespace;
} x5_source_normal_producer_v1;
typedef struct {
    int64_t from_command_index;
    int64_t to_command_index;
    int64_t node_index;
} x5_source_normal_dependency_edge_v1;
typedef struct {
    int known;
    int dependency_added;
    uint64_t command_owner;
    int64_t command_frame;
    int64_t command_index;
    int64_t producer_command_index;
    int64_t dependency_node_index;
    uint64_t command_stages;
    uint64_t texture;
    uint64_t view;
    uint64_t rd_texture;
    uint64_t tracker;
    uint64_t dependency_tracker;
    uint64_t window_viewport;
    uint64_t consumer_viewport;
    uint64_t consumer_render_target;
    uint64_t uniform_set;
    uint64_t uniform_set_driver;
    uint64_t shader;
    uint64_t shader_driver;
    uint64_t pipeline;
    uint64_t pipeline_driver;
    int64_t draw_index;
    int indirect;
    uint32_t set_index;
    uint32_t binding;
    uint32_t array_index;
    uint32_t mip;
    uint32_t layer;
    uint32_t mip_count;
    uint32_t layer_count;
    uint32_t format;
    int fallback;
    int same_image;
    uint32_t format_namespace;
    int dependency_path_present, dependency_path_complete;
    x5_source_normal_dependency_edge_v1 *dependency_path;
    size_t dependency_path_count;
} x5_source_normal_sample_v1;
typedef struct {
    int known;
    uint32_t binding;
    uint32_t array_index;
    uint64_t rd_texture;
    uint64_t texture;
    uint64_t view;
    uint64_t tracker;
    uint64_t root_tracker;
    uint32_t mip;
    uint32_t layer;
    uint32_t mip_count;
    uint32_t layer_count;
    uint32_t format;
    uint32_t format_namespace;
    int fallback;
    char *parameter_name;
    size_t parameter_name_bytes;
} x5_source_normal_material_entry_v1;

typedef struct {
    int called, known;
    int64_t token;
    uint64_t window, group, image;
    x5_source_normal_producer_v1 producer;
    x5_source_normal_sample_v1 *samples;
    size_t sample_count;
} x5_source_normal_provenance_v1;

typedef struct {
    int called, known, expectation_only;
    uint64_t material, context, owner, command_owner, window_viewport;
    uint64_t uniform_set, uniform_set_driver, layout_shader;
    int64_t generation, scope_token, command_frame;
    uint32_t layout_format, set_index;
    x5_source_normal_material_entry_v1 *bindings;
    size_t binding_count;
} x5_source_normal_material_binding_v1;



int x5_source_normal_provenance(x5_window *, int64_t, uint64_t,
    x5_source_normal_provenance_v1 *, x5_win_error *);
void x5_source_normal_provenance_dispose(x5_source_normal_provenance_v1 *);
int x5_source_normal_material_binding(x5_window *, int64_t, uint64_t,
    x5_source_normal_material_binding_v1 *, x5_win_error *);
void x5_source_normal_material_binding_dispose(x5_source_normal_material_binding_v1 *);
int x5_source_viewport_target_v1(x5_window *, void *viewport, uint64_t *consumer_viewport, uint64_t *render_target, x5_win_error *);


typedef struct {
    x5_source_render_color_v1 color;
    int depth_stencil_called, depth_stencil_result, attachments_observed;
    int64_t generation, clear_serial, initialized_aspects;
    uint64_t window, group, image, render_target;
    x5_private_scene_frame_v1 frame;
} x5_source_normal7_begin_v1;
typedef struct {
    int called, known, scope_matches, command_finished, last_recording;
    int64_t token, nonce, operation_count, operations_completed;
    int64_t generation, clear_serial, initialized_aspects;
    uint64_t window, group, image, render_target;
    x5_private_scene_frame_v1 frame;
    int provenance_known;
    x5_source_normal_producer_v1 producer;
    x5_win_error provenance_error;
} x5_source_normal7_draw_v1;
int x5_source_normal7_begin(x5_window *, int64_t, uint64_t, uint64_t,
    uint32_t, float, uint32_t, x5_source_normal7_begin_v1 *, x5_win_error *);
int x5_source_normal7_draw(x5_window *, int64_t, uint64_t,
    const x5_source_draw_operation_v1 *, size_t,
    const x5_source_draw_instance_v1 *, size_t, x5_source_normal7_draw_v1 *, x5_win_error *);

#ifdef __cplusplus
}
#endif
