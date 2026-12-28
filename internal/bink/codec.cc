//go:build bink && (linux || windows) && amd64 && cgo



#include "codec.h"
#include "media/ffmpeg_dependency.hpp"
#include <algorithm>
#include <array>
#include <atomic>
#include <cerrno>
#include <climits>
#include <cmath>
#include <cstdio>
#include <new>
#include <stdexcept>
#include <string>
#include <vector>
extern "C" {
#include <libavcodec/avcodec.h>
#include <libavformat/avformat.h>
#include <libswresample/swresample.h>
#include <libswscale/swscale.h>
int x5GoBinkReadAt(uintptr_t, uint8_t*, int, int64_t);
}

namespace {
constexpr AVRational ns{1, 1'000'000'000};
enum role {video, audio, roles};
void check(int rc, const char* operation) {
    if (rc >= 0) return;
    char text[AV_ERROR_MAX_STRING_SIZE]{};
    av_strerror(rc, text, sizeof(text));
    throw std::runtime_error(std::string(operation) + ": " + text);
}
}

struct x5_bink {
    uintptr_t source;
    int64_t size, position{};
    std::atomic<bool> cancelled{};
    AVIOContext* io{};
    AVFormatContext* format{};
    AVPacket* packet{};
    AVFrame* frame{};
    SwsContext* scaler{};
    SwrContext* resampler{};
    std::array<AVCodecContext*, roles> codecs{};
    std::array<int, roles> stream{-1, -1};
    std::array<bool, roles> sent_flush{};
    std::vector<x5_bink_track> tracks;
    x5_bink_info info{};
    std::vector<uint8_t> rgba;
    std::vector<float> stereo;
    int pending{-1}, receiving{-1}, draining{};
    bool demux_eof{}, done{};
    int64_t video_count{}, audio_position{};
    std::string error;

    x5_bink(uintptr_t handle, int64_t bytes) : source(handle), size(bytes) {}
    ~x5_bink() {
        swr_free(&resampler);
        sws_freeContext(scaler);
        av_frame_free(&frame);
        av_packet_free(&packet);
        for (auto& codec : codecs) avcodec_free_context(&codec);
        avformat_close_input(&format);
        if (io) av_freep(&io->buffer);
        avio_context_free(&io);
    }
    static int interrupted(void* opaque) {
        return static_cast<x5_bink*>(opaque)->cancelled.load(std::memory_order_relaxed);
    }
    static int read(void* opaque, uint8_t* data, int capacity) {
        auto& d = *static_cast<x5_bink*>(opaque);
        if (interrupted(opaque)) return AVERROR_EXIT;
        int n = static_cast<int>(std::min<int64_t>(d.size-d.position, capacity));
        if (n == 0) return AVERROR_EOF;
        int got = x5GoBinkReadAt(d.source, data, n, d.position);
        if (got <= 0) return AVERROR(EIO);
        d.position += got;
        return got;
    }
    static int64_t seek(void* opaque, int64_t offset, int whence) {
        auto& d = *static_cast<x5_bink*>(opaque);
        if (interrupted(opaque)) return AVERROR_EXIT;
        whence &= ~AVSEEK_FORCE;
        if (whence == AVSEEK_SIZE) return d.size;
        const int64_t origin = whence == SEEK_SET ? 0 : whence == SEEK_CUR ? d.position :
                               whence == SEEK_END ? d.size : -1;
        if (origin < 0 || offset < -origin || offset > d.size-origin) return AVERROR(EINVAL);
        return d.position = origin+offset;
    }
    void open(int mode, int track) {
        static const auto dependency = x3::media::verify_ffmpeg_dependency();
        (void)dependency;
        auto* buffer = static_cast<uint8_t*>(av_malloc(32768));
        if (!buffer) throw std::bad_alloc();
        io = avio_alloc_context(buffer, 32768, 0, this, read, nullptr, seek);
        if (!io) { av_free(buffer); throw std::bad_alloc(); }
        format = avformat_alloc_context();
        if (!format) throw std::bad_alloc();
        format->pb = io;
        format->flags |= AVFMT_FLAG_CUSTOM_IO;
        format->max_streams = INT_MAX;
        format->interrupt_callback = {interrupted,this};
        const auto* demuxer = av_find_input_format("bink");
        if (!demuxer) throw std::runtime_error("Bink demuxer unavailable");
        check(avformat_open_input(&format, nullptr, demuxer, nullptr), "open");
        for (unsigned i = 0; i < format->nb_streams; ++i) {
            auto* s = format->streams[i];
            const auto* p = s->codecpar;
            s->discard = AVDISCARD_ALL;
            if (p->codec_id == AV_CODEC_ID_BINKVIDEO) stream[video] = i;
            if (p->codec_type == AVMEDIA_TYPE_AUDIO)
                tracks.push_back({static_cast<int>(i),s->id,p->sample_rate,p->ch_layout.nb_channels});
        }
        if (stream[video] < 0) throw std::runtime_error("missing Bink video");
        const auto* v = format->streams[stream[video]];
        info.width = v->codecpar->width;
        info.height = v->codecpar->height;
        info.frames = v->duration;
        if (info.width <= 0 || info.width > INT_MAX/4 || info.height <= 0 || info.frames <= 0 ||
            v->time_base.num <= 0 || v->time_base.den <= 0)
            throw std::runtime_error("invalid Bink video metadata");
        info.fps_num = v->time_base.den;
        info.fps_den = v->time_base.num;
        info.duration_ns = av_rescale_q(info.frames,v->time_base,ns);
        if (info.duration_ns <= 0) throw std::runtime_error("duration cannot be represented");
        info.track_count = static_cast<int>(tracks.size());
        if (mode == 2 || (mode == 0 && !tracks.empty())) {
            if (track < 0 || track >= info.track_count) throw std::runtime_error("no such Bink audio track");
            stream[audio] = tracks[track].stream;
        }
        if (mode == 2) stream[video] = -1;
        for (int k = 0; k < roles; ++k) {
            if (stream[k] < 0) continue;
            auto* s = format->streams[stream[k]];
            s->discard = AVDISCARD_DEFAULT;
            const auto* p = s->codecpar;
            const auto* decoder = avcodec_find_decoder(p->codec_id);
            if (!decoder) throw std::runtime_error("Bink codec unavailable");
            auto*& codec = codecs[k];
            codec = avcodec_alloc_context3(decoder);
            if (!codec) throw std::bad_alloc();
            check(avcodec_parameters_to_context(codec,p),"codec parameters");
            codec->thread_count = 1;
            codec->pkt_timebase = s->time_base;
            codec->err_recognition = AV_EF_CRCCHECK | AV_EF_BITSTREAM | AV_EF_BUFFER | AV_EF_EXPLODE;
            codec->flags |= AV_CODEC_FLAG_BITEXACT;
            check(avcodec_open2(codec,decoder,nullptr),"codec open");
        }
        packet = av_packet_alloc();
        frame = av_frame_alloc();
        if (!packet || !frame) throw std::bad_alloc();
    }
    int64_t audio_pts() const {
        return av_rescale_q(audio_position, {1,codecs[audio]->sample_rate}, ns);
    }
    int convert_audio(x5_bink_sample& sample, int input_count, const uint8_t** input) {
        const int capacity = swr_get_out_samples(resampler, input_count);
        check(capacity,"audio output size");
        if (!capacity) return 0;
        stereo.resize(static_cast<size_t>(capacity)*2);
        auto* data = reinterpret_cast<uint8_t*>(stereo.data());
        const int count = swr_convert(resampler,&data,capacity,input,input_count);
        check(count,"audio conversion");
        sample.stereo = stereo.data();
        sample.count = static_cast<size_t>(count)*2;
        audio_position += count;
        return count;
    }
    bool convert(int kind, x5_bink_sample& sample) {
        if ((frame->flags & AV_FRAME_FLAG_CORRUPT) || frame->decode_error_flags)
            throw std::runtime_error("corrupt Bink frame");
        const auto pts = frame->best_effort_timestamp;
        const auto tb = format->streams[stream[kind]]->time_base;
        sample.kind = kind+1;
        if (kind == video) {
            sample.pts_ns = av_rescale_q(pts == AV_NOPTS_VALUE ? video_count : pts, tb, ns);
            if (frame->width != info.width || frame->height != info.height || video_count >= info.frames)
                throw std::runtime_error("Bink video dimensions or frame count changed");
            rgba.resize(static_cast<size_t>(info.width)*info.height*4);
            scaler = sws_getCachedContext(scaler,info.width,info.height,static_cast<AVPixelFormat>(frame->format),
                info.width,info.height,AV_PIX_FMT_RGBA,SWS_BILINEAR,nullptr,nullptr,nullptr);
            if (!scaler) throw std::runtime_error("Bink RGBA conversion unavailable");
            uint8_t* output[] = {rgba.data(),nullptr,nullptr,nullptr};
            const int stride[] = {info.width*4,0,0,0};
            if (sws_scale(scaler,frame->data,frame->linesize,0,info.height,output,stride) != info.height)
                throw std::runtime_error("incomplete Bink RGBA conversion");
            sample.rgba = rgba.data();
            sample.count = rgba.size();
            ++video_count;
        } else {
            if (frame->nb_samples <= 0 || frame->sample_rate <= 0 ||
                frame->sample_rate != codecs[audio]->sample_rate ||
                av_channel_layout_compare(&frame->ch_layout,&codecs[audio]->ch_layout) != 0 ||
                frame->format != codecs[audio]->sample_fmt) throw std::runtime_error("Bink audio format changed");
            if (!resampler) {
                const AVChannelLayout layout = AV_CHANNEL_LAYOUT_STEREO;
                check(swr_alloc_set_opts2(&resampler,&layout,AV_SAMPLE_FMT_FLT,frame->sample_rate,
                    &frame->ch_layout,static_cast<AVSampleFormat>(frame->format),frame->sample_rate,0,nullptr),
                    "audio conversion setup");
                check(swr_init(resampler),"audio conversion init");
            }

            if (pts != AV_NOPTS_VALUE)
                audio_position = av_rescale_q(pts,tb,{1,frame->sample_rate});
            sample.pts_ns = audio_pts();
            convert_audio(sample,frame->nb_samples,const_cast<const uint8_t**>(frame->extended_data));
        }
        av_frame_unref(frame);
        return sample.count != 0;
    }
    int next(x5_bink_sample& out) {
        while (!done) {
            if (interrupted(this)) throw std::runtime_error("Bink decode cancelled");
            if (receiving >= 0) {
                const int kind = receiving;
                const int rc = avcodec_receive_frame(codecs[kind],frame);
                if (rc == 0) {
                    if (convert(kind,out)) return 1;
                    continue;
                }
                if (rc != AVERROR(EAGAIN) && rc != AVERROR_EOF) check(rc,"receive frame");
                receiving = -1;
                if (rc == AVERROR_EOF) {
                    if (!sent_flush[kind]) throw std::runtime_error("unexpected codec EOF");
                    ++draining;
                } else if (sent_flush[kind]) throw std::runtime_error("codec drain made no progress");
                continue;
            }
            if (pending >= 0) {
                receiving = pending;
                const int rc = avcodec_send_packet(codecs[pending],packet);
                if (rc == AVERROR(EAGAIN)) continue;
                check(rc,"send packet");
                pending = -1;
                av_packet_unref(packet);
                continue;
            }
            if (!demux_eof) {
                const int rc = av_read_frame(format,packet);
                if (rc == AVERROR_EOF) {
                    if (io->error && io->error != AVERROR_EOF) check(io->error,"VFS read");
                    demux_eof = true;
                    continue;
                }
                check(rc,"read packet");
                if (packet->stream_index == stream[video]) pending = video;
                else if (packet->stream_index == stream[audio]) pending = audio;
                else { av_packet_unref(packet); continue; }
                if (packet->flags & AV_PKT_FLAG_CORRUPT) throw std::runtime_error("corrupt Bink packet");
                continue;
            }
            if (draining < roles) {
                if (!codecs[draining]) { ++draining; continue; }
                const int rc = avcodec_send_packet(codecs[draining],nullptr);
                if (rc == AVERROR_EOF) { ++draining; continue; }
                if (rc != AVERROR(EAGAIN)) { check(rc,"flush codec"); sent_flush[draining] = true; }
                receiving = draining;
                continue;
            }
            if (resampler && swr_get_delay(resampler,codecs[audio]->sample_rate) > 0) {
                out.kind = audio+1;
                out.pts_ns = audio_pts();
                if (convert_audio(out,0,nullptr)) return 1;
                throw std::runtime_error("audio converter drain made no progress");
            }
            if (codecs[video] && video_count != info.frames) throw std::runtime_error("incomplete Bink video at EOF");
            done = true;
        }
        return 0;
    }
};

x5_bink *x5_bink_create(uintptr_t handle, int64_t size) {
    return new(std::nothrow) x5_bink(handle,size);
}
int x5_bink_open(x5_bink* d,int mode,int track,x5_bink_info* info) {
    try { d->open(mode,track); *info = d->info; return 0; }
    catch (const std::exception& e) { d->error = e.what(); return -1; }
}
x5_bink_track x5_bink_audio_track(x5_bink* d,int index) { return d->tracks[index]; }
int x5_bink_next(x5_bink* d,x5_bink_sample* out) {
    *out = {};
    try { return d->next(*out); }
    catch (const std::exception& e) { d->error = e.what(); return -1; }
}
void x5_bink_cancel(x5_bink* d) { d->cancelled.store(true,std::memory_order_relaxed); }
const char* x5_bink_error(x5_bink* d) { return d->error.c_str(); }
void x5_bink_destroy(x5_bink* d) { delete d; }
