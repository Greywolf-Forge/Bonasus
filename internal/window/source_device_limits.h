#pragma once
#include "window.h"
#ifdef __cplusplus
extern "C" {
#endif


typedef struct {
    uint32_t api_version, driver_version, vendor_id, device_id, device_type;
    uint32_t per_stage_sampled_images, descriptor_set_sampled_images;
    uint32_t per_stage_samplers, descriptor_set_samplers;
    uint32_t per_stage_uniform_buffers, descriptor_set_uniform_buffers;
    uint32_t per_stage_storage_buffers, descriptor_set_storage_buffers;
    uint32_t per_stage_storage_images, descriptor_set_storage_images;
    uint32_t bound_descriptor_sets, push_constants_bytes, uniform_buffer_bytes;
    uint32_t per_stage_resources, fragment_output_attachments, color_attachments;
    uint32_t fragment_combined_output_resources;
} x5_source_vulkan_limits;

int x5_window_source_vulkan_limits_v1(x5_window *, x5_source_vulkan_limits *, x5_win_error *);
#ifdef __cplusplus
}
#endif
