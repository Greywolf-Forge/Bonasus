#pragma once
#include "texture.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct x5_unit_mesh x5_unit_mesh;
typedef struct x5_unit_mesh_data x5_unit_mesh_data;


typedef struct x5_unit_program x5_unit_program;




enum { X5_SPATIAL_PROGRAM_NONE = 0, X5_SPATIAL_PROGRAM_ENV_SRC_ALPHA_ADD_TEST_OFF = 1, X5_SPATIAL_PROGRAM_ONE_ONE_GREATER = 2, X5_SPATIAL_PROGRAM_TYPE1_MULTIPLY = 3, X5_SPATIAL_PROGRAM_WEIGHTED = 4 };
x5_unit_program *x5_unit_program_retain(x5_window*,const char *code,int kind,x5_win_error*);
int x5_unit_program_same(x5_unit_program*,x5_unit_mesh*);

int x5_unit_mesh_rebind_program(x5_unit_mesh*,x5_unit_program*,x5_win_error*);
void x5_unit_program_drop(x5_unit_program*);


enum {
    X5_LAYOUT_UV = 1, X5_LAYOUT_UV2 = 2, X5_LAYOUT_NORMAL = 4,
    X5_LAYOUT_TANGENT = 8, X5_LAYOUT_BINORMAL = 16, X5_LAYOUT_RGBA = 32,
    X5_LAYOUT_UV3 = 64, X5_LAYOUT_MULTI = 128
};

void x5_unit_program_record(x5_window*,size_t count,size_t bytes);
int x5_loading_shaders(x5_window*,int active);
int x5_loading_shader_next(x5_window*,int32_t variant,uint64_t specialization,int *found,int32_t *status,x5_win_error*);
const char *x5_unit_program_history(x5_window*,size_t *bytes);
int x5_unit_program_preview(x5_unit_program*,void *instance,void *viewport,uint8_t layout,x5_win_error*);

enum { X5_SHADER_UNAVAILABLE = 0, X5_SHADER_LINKED = 1, X5_SHADER_REJECTED = 2, X5_SHADER_DEVICE_READY = 3 };

enum { X5_SHADER_FAMILY_GLES3 = 1, X5_SHADER_FAMILY_FORWARD_CLUSTERED = 2 };

int x5_unit_program_observe_variant(x5_unit_program*,int32_t family,int32_t variant,uint64_t specialization,int32_t *status,x5_win_error*);

int x5_unit_program_compile_variant(x5_unit_program*,int32_t variant,uint64_t specialization,int32_t *status,x5_win_error*);

int x5_unit_program_set_state_manager(x5_unit_program*,x5_window*,x5_win_error*);
int x5_unit_program_inherit_state_manager(x5_unit_program*,x5_unit_program*,x5_win_error*);

x5_unit_mesh_data *x5_unit_mesh_data_queue(x5_window*,const float*,const float*,const float*,const float*,const float*,const float*,const uint8_t*,size_t,const int32_t*,size_t,const float*,x5_win_error*);

x5_unit_mesh_data *x5_unit_mesh_data_queue_mutable(x5_window*,const float*,const float*,const float*,const float*,const float*,const float*,const uint8_t*,size_t,const int32_t*,size_t,x5_win_error*);
int x5_unit_mesh_data_deformed_update(x5_unit_mesh_data*,const float*,const float*,const float*,const float*,const float*,const float*,const uint8_t*,size_t,x5_win_error*);

x5_unit_mesh_data *x5_particle_mesh_data_queue(x5_window*,const float*,const float*,const float*,const uint8_t*,size_t,const int32_t*,size_t,x5_win_error*);

int x5_particle_mesh_data_update(x5_unit_mesh_data*,const float*,const float*,const float*,const uint8_t*,size_t,x5_win_error*);
int x5_unit_mesh_data_flush(x5_window*,x5_win_error*);
int x5_unit_mesh_data_complete(x5_unit_mesh_data*,x5_win_error*);
x5_unit_mesh *x5_unit_mesh_data_bind(x5_unit_mesh_data*,void*,void *target,x5_texture*,const char*,void** material,x5_win_error*);

x5_unit_mesh *x5_unit_mesh_data_bind_typed(x5_unit_mesh_data*,void*,void *target,x5_texture*,const char*,int kind,void** material,x5_win_error*);

x5_unit_mesh *x5_unit_mesh_data_bind_program(x5_unit_mesh_data*,void*,void *target,x5_texture*,x5_unit_program*,void** material,x5_win_error*);
void x5_unit_mesh_data_drop(x5_unit_mesh_data*);

int x5_unit_mesh_data_same(x5_unit_mesh_data*,x5_unit_mesh*);

typedef struct x5_unit_surface_layout {
    uint64_t format;
    int64_t vertices,indices,primitive;
    int64_t vertex_stride,attribute_stride,position_offset,normal_offset,uv_offset,uv1_offset;
} x5_unit_surface_layout;
int x5_unit_mesh_data_surface_readback(x5_window*,x5_unit_mesh_data*,uint8_t*,size_t,uint8_t*,size_t,x5_unit_surface_layout*,x5_win_error*);

int x5_unit_mesh_data_surface_readback_immutable_v1(x5_window*,x5_unit_mesh_data*,uint8_t*,size_t,uint8_t*,size_t,x5_unit_surface_layout*,x5_win_error*);
int x5_mesh_texture_chain(x5_unit_mesh*,void*,const char*,x5_texture*,x5_texture* const*,size_t,x5_win_error*);

typedef struct x5_texture_span { size_t bytes, count; } x5_texture_span;
int x5_mesh_texture_chains(x5_unit_mesh*,void*,const char*,size_t,x5_texture* const*,size_t,const x5_texture_span*,size_t,x5_win_error*);
int x5_unit_mesh_transform(x5_unit_mesh*,void*,const float*,x5_win_error*);

int x5_unit_mesh_dynamic_transform(x5_unit_mesh*,void*,const float*,x5_win_error*);
x5_unit_mesh *x5_unit_mesh_create(x5_window*,void*,void *target,x5_texture*,const char*,const float*,const float*,const float*,const float*,const float*,const float*,const uint8_t*,size_t,const int32_t*,size_t,void** material,x5_win_error*);


x5_unit_mesh *x5_unit_mesh_create_typed(x5_window*,void*,void *target,x5_texture*,const char*,int kind,const float*,const float*,const float*,const float*,const float*,const float*,const uint8_t*,size_t,const int32_t*,size_t,void** material,x5_win_error*);

int x5_unit_mesh_ground_validate_v3(x5_unit_mesh*,void *instance,void *material,int profile,int *visible,uint64_t *retained_material_id,x5_win_error*);
void *x5_unit_mesh_material_pass(x5_unit_mesh*,void *instance,void *target,x5_win_error*);
int x5_unit_mesh_target_validate(x5_unit_mesh*,void *instance,void *target,int expected,int pending,x5_win_error*);
int x5_unit_mesh_target_validate_profile(x5_unit_mesh*,void *instance,void *target,int expected_profile,int pending,x5_win_error*);


void *x5_unit_mesh_new_material(x5_unit_mesh*,const char *shader,x5_win_error*);

void *x5_unit_mesh_new_material_typed(x5_unit_mesh*,const char *shader,int kind,x5_win_error*);
int x5_screen_space_mesh(x5_unit_mesh*,void *instance,x5_win_error*);
int x5_unit_mesh_update(x5_unit_mesh*,const float*,size_t,x5_win_error*);
int x5_unit_mesh_deformed_update(x5_unit_mesh *,const float *xyz,const float *uv,const float *aux_uv,const float *normal,const float *tangent,const float *binormal,const uint8_t *rgba,size_t,x5_win_error *);
int x5_particle_mesh_update(x5_unit_mesh*,const float* positions,const float* uv,const uint8_t* rgba,size_t vertices,x5_win_error*);
int x5_unit_mesh_uv(x5_unit_mesh*,const float*,const float*,size_t,x5_win_error*);
int x5_spatial_texture(x5_unit_mesh*,x5_texture*,const char*,x5_win_error*);
int x5_spatial_material_texture(x5_unit_mesh*,void *material,x5_texture*,const char*,x5_win_error*);

int x5_spatial_material_texture_clear(x5_unit_mesh*,void*,const char*,x5_win_error*);
int x5_unit_mesh_mip(x5_unit_mesh*,x5_texture*,int,x5_win_error*);
void x5_unit_mesh_drop(x5_unit_mesh*);
#ifdef __cplusplus
}
#endif
#ifdef __cplusplus
extern "C" {
#endif

int x5_unit_rigid_pose_sample(x5_unit_mesh*,uint64_t,const float*,x5_win_error*);

typedef struct x5_skin_output { uint32_t *words;size_t rows;uint32_t *dirty; } x5_skin_output;
int x5_skin_stream_bind(x5_unit_mesh*,x5_texture*,int,size_t,x5_win_error*);
int x5_unit_pose_sample(x5_unit_mesh*,void*,const x5_unit_mesh*,uint64_t,x5_skin_output,int*,x5_win_error*);


int x5_texture_sampling(x5_window*,const float*,x5_win_error*);
int x5_unit_pose_clock(x5_window*,int,uint64_t,float,x5_win_error*);
int x5_unit_mesh_skin_rows(x5_unit_mesh*,const uint32_t*,size_t,x5_skin_output,x5_win_error*);
int x5_unit_mesh_stage_skin_rows(x5_unit_mesh*,const uint32_t*,size_t,x5_win_error*);
int x5_unit_mesh_stage_invview(x5_unit_mesh*,const uint32_t*,size_t,x5_win_error*);
int x5_unit_mesh_stage_bounds(x5_unit_mesh*,void*,const float*,x5_win_error*);
int x5_unit_mesh_restore_skin(x5_unit_mesh*,void*,x5_skin_output,x5_win_error*);
x5_unit_mesh *x5_skin_group_create(x5_unit_mesh*,void*,const char*,size_t,size_t,const float*,x5_win_error*);

int x5_skin_group_gloss_match(const x5_unit_mesh*,x5_unit_mesh* const*,size_t);
int x5_skin_group_update(x5_unit_mesh*,void*,x5_unit_mesh* const*,size_t,size_t,int,x5_skin_output,x5_win_error*);
int x5_unit_mesh_fx_rows(x5_unit_mesh*,int,const uint32_t*,size_t,x5_win_error*);
int x5_unit_mesh_fow_rows(x5_unit_mesh*,const uint32_t*,size_t,x5_win_error*);
int x5_unit_mesh_invview_rows(x5_unit_mesh*,const uint32_t*,size_t,x5_win_error*);
int x5_unit_mesh_viewproj_rows(x5_unit_mesh*,const uint32_t*,size_t,x5_win_error*);
int x5_unit_mesh_decal_rows(x5_unit_mesh*,const uint32_t*,size_t,x5_win_error*);

int x5_unit_mesh_source_bounds(x5_unit_mesh*,void*,const float*,x5_win_error*);
#ifdef __cplusplus
}
#endif
