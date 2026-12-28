//go:build pulse && linux && cgo

#include "pulse.h"
#include <string.h>
#include "_cgo_export.h"



static void server(pa_context *ctx, const pa_server_info *s, void *data) {
    x5_go_pulse_server((uintptr_t)data, s != NULL, s ? s->cookie : 0,
                       s ? (char*)s->default_sink_name : NULL,
                       s ? (char*)s->default_source_name : NULL);
}
static void sink(pa_context *ctx, const pa_sink_info *s, int eol, void *data) {
    x5_go_pulse_row((uintptr_t)data, 0, eol, s != NULL, s ? s->index : PA_INVALID_INDEX,
                    s ? (char*)s->name : NULL, s ? (char*)s->description : NULL, 0);
}
static void source(pa_context *ctx, const pa_source_info *s, int eol, void *data) {
    x5_go_pulse_row((uintptr_t)data, 1, eol, s != NULL, s ? s->index : PA_INVALID_INDEX,
                    s ? (char*)s->name : NULL, s ? (char*)s->description : NULL,
                    s && s->monitor_of_sink != PA_INVALID_INDEX);
}
pa_operation *x5_server_info(pa_context *ctx, uintptr_t token) {
    return pa_context_get_server_info(ctx, server, (void*)token);
}
pa_operation *x5_sink_list(pa_context *ctx, uintptr_t token) {
    return pa_context_get_sink_info_list(ctx, sink, (void*)token);
}
pa_operation *x5_source_list(pa_context *ctx, uintptr_t token) {
    return pa_context_get_source_info_list(ctx, source, (void*)token);
}


pa_stream *x5_voice_stream(pa_context *c,const char *name,uint32_t rate,uint32_t channels,float gain,pa_sample_format_t format,pa_stream_flags_t flags) {
 pa_sample_spec spec={format,rate,(uint8_t)channels};
 if(!pa_sample_spec_valid(&spec)) return NULL;
 pa_stream *s=pa_stream_new(c,name,&spec,NULL);
 if(!s)return NULL;
 pa_buffer_attr attr;
 memset(&attr,0xff,sizeof(attr));
 attr.tlength=(uint32_t)pa_usec_to_bytes(120000,&spec);
 pa_cvolume v;
 pa_cvolume_set(&v,spec.channels,pa_sw_volume_from_linear(gain));
 if(pa_stream_connect_playback(s,NULL,&attr,PA_STREAM_ADJUST_LATENCY|flags,&v,NULL)<0){pa_stream_unref(s);return NULL;}
 return s;
}
