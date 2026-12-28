#pragma once
#include "window.h"
#include "unit_mesh.h"
#ifdef __cplusplus
extern "C" {
#endif



enum {
    X5_VERTEX_EXECUTION_UNAVAILABLE = 0,
    X5_VERTEX_PROGRAMMABLE_ONLY = 1,
    X5_VERTEX_SOFTWARE_PROCESSING = 2,
    X5_VERTEX_FIXED_FUNCTION = 3
};
typedef struct {
    uint32_t backend, mode;
} x5_vertex_execution;
typedef struct {
    uint32_t backend, maximum_bindings, maximum_attributes;
} x5_vertex_input_limits;
typedef struct {
    x5_vertex_input_limits limits;
    uint64_t array_format;
} x5_vertex_input_layout;

int x5_window_vertex_execution_v1(x5_window *, x5_vertex_execution *, x5_win_error *);
int x5_window_require_vertex_execution_v1(x5_window *, uint32_t mode, x5_win_error *);
int x5_window_vertex_input_limits_v1(x5_window *, x5_vertex_input_limits *, x5_win_error *);
int x5_unit_mesh_data_vertex_input_v1(x5_window *, x5_unit_mesh_data *, x5_vertex_input_layout *, x5_win_error *);
#ifdef __cplusplus
}
#endif
