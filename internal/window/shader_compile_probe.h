// SPDX-License-Identifier: MIT
#pragma once
#include "unit_mesh.h"
#ifdef X5_SHADER_COMPILE_PROBE
#ifdef __cplusplus
extern "C" {
#endif
typedef struct x5_shader_probe_resource x5_shader_probe_resource;
typedef struct {
    uint32_t current_program;
    int64_t maximum_uniform_block_bytes;
    char renderer[256], version[256];
} x5_shader_probe_gl;
int x5_shader_probe_observe(x5_window*,x5_shader_probe_gl*,x5_win_error*);

int x5_shader_probe_material_program(x5_unit_program*,void *material,int32_t *same,x5_win_error*);


x5_shader_probe_resource *x5_shader_probe_new(x5_window*,const char*,x5_win_error*);
int x5_shader_probe_material(x5_shader_probe_resource*,void **,x5_win_error*);
int x5_shader_probe_set_code(x5_shader_probe_resource*,const char*,x5_win_error*);
int x5_shader_probe_retire(x5_shader_probe_resource*,x5_win_error*);
int x5_shader_probe_query_key(x5_shader_probe_resource*,int32_t family,int32_t,uint64_t,int32_t*,x5_win_error*);
int x5_shader_probe_query(x5_shader_probe_resource*,int32_t,uint64_t,int32_t*,x5_win_error*);
void x5_shader_probe_drop(x5_shader_probe_resource*);
#ifdef __cplusplus
}
#endif
#endif
