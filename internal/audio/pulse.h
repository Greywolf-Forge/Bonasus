#pragma once
#include <stdint.h>
#include <pulse/pulseaudio.h>

pa_operation *x5_server_info(pa_context *ctx, uintptr_t token);
pa_operation *x5_sink_list(pa_context *ctx, uintptr_t token);
pa_operation *x5_source_list(pa_context *ctx, uintptr_t token);


pa_stream *x5_voice_stream(pa_context *, const char *, uint32_t, uint32_t, float, pa_sample_format_t, pa_stream_flags_t);
