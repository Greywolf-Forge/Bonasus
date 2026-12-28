// SPDX-License-Identifier: MIT
#include "wav_decode.hpp"
#include "resident_ima_profile.hpp"
#include <stdexcept>
#include <string>
#include <utility>
#ifdef X3_AUDIO_WITH_FFMPEG
#include "media/ffmpeg_dependency.hpp"
#include <algorithm>
#include <array>
#include <cerrno>
#include <cstdio>
#include <cstring>
#include <limits>
extern "C" {
#include <libavcodec/avcodec.h>
#include <libavformat/avformat.h>
#include <libavutil/error.h>
}
#endif

namespace x3::audio {
#ifdef X3_AUDIO_WITH_FFMPEG
namespace {
constexpr int packet_bytes = 65'536;
[[noreturn]] void fail(const char* reason) {
    throw std::runtime_error(std::string("WAV decode: ") + reason);
}
[[noreturn]] void native_fail(const char* operation, int code) {
    std::array<char, AV_ERROR_MAX_STRING_SIZE> message{};
    av_strerror(code, message.data(), message.size());
    throw std::runtime_error(std::string("WAV decode ") + operation + ": " + message.data());
}
AVCodecID codec_id(WavEncoding encoding) {
    switch (encoding) {
    case WavEncoding::pcm_u8: return AV_CODEC_ID_PCM_U8;
    case WavEncoding::pcm_s16le: return AV_CODEC_ID_PCM_S16LE;
    case WavEncoding::ima_adpcm: return AV_CODEC_ID_ADPCM_IMA_WAV;
    case WavEncoding::ms_adpcm: return AV_CODEC_ID_ADPCM_MS;
    }
    fail("unsupported encoding");
}
AVSampleFormat sample_format(WavEncoding encoding) {
    if (encoding == WavEncoding::pcm_u8) return AV_SAMPLE_FMT_U8;
    if (encoding == WavEncoding::ima_adpcm) return AV_SAMPLE_FMT_S16P;
    return AV_SAMPLE_FMT_S16;
}




void mask_ancillary(std::vector<std::uint8_t>& bytes, std::stop_token stop) {
    for (std::size_t pos = 12; pos < bytes.size();) {
        if (stop.stop_requested()) fail("cancelled");
        const std::string_view tag(reinterpret_cast<const char*>(bytes.data() + pos), 4);
        const std::size_t size = std::uint32_t(bytes[pos+4]) | (std::uint32_t(bytes[pos+5]) << 8) |
            (std::uint32_t(bytes[pos+6]) << 16) | (std::uint32_t(bytes[pos+7]) << 24);
        if (tag != "fmt " && tag != "fact" && tag != "data")
            std::memcpy(bytes.data() + pos, "JUNK", 4);
        pos += 8 + size + (size & 1U);
    }
}
struct Decoder {
    const std::vector<std::uint8_t> input;
    const std::stop_token stop;
    WavPcm16 output;
    std::span<std::int16_t> tail;
    std::size_t position{};
    std::uint64_t packet_total{};
    AVIOContext* io{};
    AVFormatContext* format{};
    AVCodecContext* codec{};
    AVPacket* packet{};
    AVFrame* frame{};
    AVDictionary* options{};

    Decoder(std::vector<std::uint8_t> bytes, WavInfo info, std::stop_token cancel)
        : input(std::move(bytes)), stop(cancel), output{info, 0, {}} {}
    ~Decoder() {
        av_dict_free(&options);
        av_frame_free(&frame);
        av_packet_free(&packet);
        avcodec_free_context(&codec);
        avformat_close_input(&format);

        if (io) av_freep(&io->buffer);
        avio_context_free(&io);
    }
    Decoder(const Decoder&) = delete;
    Decoder& operator=(const Decoder&) = delete;
    void check_cancel() const { if (stop.stop_requested()) fail("cancelled"); }
    static int interrupted(void* opaque) {
        return static_cast<Decoder*>(opaque)->stop.stop_requested();
    }
    static int read(void* opaque, std::uint8_t* target, int capacity) {
        auto& self = *static_cast<Decoder*>(opaque);
        if (self.stop.stop_requested()) return AVERROR_EXIT;
        if (capacity <= 0) return AVERROR(EINVAL);
        const auto size = std::min(self.input.size() - self.position, static_cast<std::size_t>(capacity));
        if (!size) return AVERROR_EOF;
        std::memcpy(target, self.input.data() + self.position, size);
        self.position += size;
        return static_cast<int>(size);
    }
    static std::int64_t seek(void* opaque, std::int64_t offset, int whence) {
        auto& self = *static_cast<Decoder*>(opaque);
        if (self.stop.stop_requested()) return AVERROR_EXIT;
        whence &= ~AVSEEK_FORCE;
        if (whence == AVSEEK_SIZE) return static_cast<std::int64_t>(self.input.size());
        const auto length = static_cast<std::int64_t>(self.input.size());
        const std::int64_t origin = whence == SEEK_SET ? 0 : whence == SEEK_CUR ?
            static_cast<std::int64_t>(self.position) : whence == SEEK_END ? length : -1;
        if (origin < 0 || offset < -origin || offset > length - origin) return AVERROR(EINVAL);
        self.position = static_cast<std::size_t>(origin + offset);
        return static_cast<std::int64_t>(self.position);
    }
    void open() {
        check_cancel();
        const auto dependency = media::verify_ffmpeg_dependency();
        if (!dependency.wav) fail("configured FFmpeg profile has no WAV capability");
        if (input.size() > static_cast<std::uint64_t>(std::numeric_limits<std::int64_t>::max()))
            fail("input cannot be addressed by AVIO");
        auto* buffer = static_cast<std::uint8_t*>(av_malloc(32'768));
        if (!buffer) throw std::bad_alloc();
        io = avio_alloc_context(buffer, 32'768, 0, this, read, nullptr, seek);
        if (!io) { av_free(buffer); throw std::bad_alloc(); }
        format = avformat_alloc_context();
        if (!format) throw std::bad_alloc();
        format->pb = io;
        format->flags |= AVFMT_FLAG_CUSTOM_IO;
        format->max_streams = 1;
        format->interrupt_callback = {interrupted, this};
        const auto* demuxer = av_find_input_format("wav");
        if (!demuxer) fail("WAV demuxer unavailable");
        int rc = av_dict_set_int(&options, "max_size", packet_bytes, 0);
        if (rc < 0) native_fail("packet limit", rc);
        rc = avformat_open_input(&format, nullptr, demuxer, &options);
        check_cancel();
        if (rc < 0) native_fail("open", rc);
        if (av_dict_count(options)) fail("unconsumed demuxer option");
        if (format->nb_streams != 1 || !format->streams[0]->codecpar)
            fail("unsupported stream count");
        const auto& info = output.info;
        const auto* parameters = format->streams[0]->codecpar;
        if (parameters->codec_type != AVMEDIA_TYPE_AUDIO || parameters->codec_id != codec_id(info.encoding) ||
            parameters->sample_rate != static_cast<int>(info.sample_rate) ||
            parameters->ch_layout.nb_channels != info.channels ||
            parameters->block_align != info.block_align || parameters->bits_per_coded_sample != info.bits_per_sample)
            fail("native metadata differs from admitted WAV");
        const auto* implementation = avcodec_find_decoder(parameters->codec_id);
        if (!implementation) fail("decoder unavailable");
        codec = avcodec_alloc_context3(implementation);
        if (!codec) throw std::bad_alloc();
        rc = avcodec_parameters_to_context(codec, parameters);
        if (rc < 0) native_fail("parameters", rc);
        codec->thread_count = 1;
        codec->pkt_timebase = format->streams[0]->time_base;


        codec->max_samples = static_cast<std::int64_t>(std::min<std::uint64_t>(
            info.capacity_frames, packet_bytes)) * info.channels;
        codec->flags |= AV_CODEC_FLAG_BITEXACT;
        codec->err_recognition = AV_EF_CRCCHECK | AV_EF_BITSTREAM | AV_EF_BUFFER | AV_EF_EXPLODE;
        rc = avcodec_open2(codec, implementation, nullptr);
        check_cancel();
        if (rc < 0) native_fail("codec open", rc);
        packet = av_packet_alloc();
        frame = av_frame_alloc();
        if (!packet || !frame) throw std::bad_alloc();
        const auto count = info.logical_frames * info.channels;
        if (count > output.samples.max_size()) fail("output cannot be addressed");
        output.samples.resize(static_cast<std::size_t>(count));
    }
    void copy_frame() {
        const auto& info = output.info;
        if ((frame->flags & AV_FRAME_FLAG_CORRUPT) || frame->decode_error_flags)
            fail("corrupt decoded frame");
        if (frame->nb_samples <= 0 || frame->nb_samples > packet_bytes ||
            frame->sample_rate != static_cast<int>(info.sample_rate) ||
            frame->ch_layout.nb_channels != info.channels ||
            av_channel_layout_compare(&frame->ch_layout, &codec->ch_layout) != 0 ||
            frame->format != sample_format(info.encoding))
            fail("changed sample format or native frame limit");
        const auto frames = static_cast<std::uint64_t>(frame->nb_samples);
        if (frames > info.capacity_frames - output.decoded_frames)
            fail("decoded capacity exceeded");
        const bool planar = frame->format == AV_SAMPLE_FMT_S16P;
        const auto bytes_per_sample = frame->format == AV_SAMPLE_FMT_U8 ? 1U : 2U;
        const auto plane_bytes = frames * bytes_per_sample * (planar ? 1U : info.channels);
        if (!frame->extended_data || frame->linesize[0] < 0 ||
            static_cast<std::uint64_t>(frame->linesize[0]) < plane_bytes)
            fail("short decoded audio plane");
        const unsigned planes = planar ? info.channels : 1;
        for (unsigned c = 0; c < planes; ++c)
            if (!frame->extended_data[c]) fail("missing decoded audio plane");
        const auto take = output.decoded_frames < info.logical_frames ?
            std::min(frames, info.logical_frames - output.decoded_frames) : 0;
        const auto start = static_cast<std::size_t>(output.decoded_frames < info.logical_frames ?
            output.decoded_frames * info.channels : output.samples.size());
        const auto samples = static_cast<std::size_t>(take * info.channels);
        if (frame->format == AV_SAMPLE_FMT_U8) {
            for (std::size_t i = 0; i < samples; ++i)
                output.samples[start + i] = static_cast<std::int16_t>((int(frame->extended_data[0][i]) - 128) * 256);
        } else if (!planar) {
            if (samples) std::memcpy(output.samples.data() + start, frame->extended_data[0], samples * sizeof(std::int16_t));
        } else {
            for (std::size_t i = 0; i < take; ++i)
                for (unsigned c = 0; c < info.channels; ++c)
                    std::memcpy(&output.samples[start + i * info.channels + c],
                                frame->extended_data[c] + i * sizeof(std::int16_t), sizeof(std::int16_t));
        }
        if (!tail.empty() && take < frames) {

            const auto start_word = (output.decoded_frames + take - info.logical_frames) * info.channels;
            const auto remaining_words = (frames - take) * info.channels;
            if (start_word > tail.size() || remaining_words > tail.size() - start_word)
                fail("IMA playback tail exceeds selected span");
            for (std::size_t i = 0; i < frames - take; ++i)
                for (unsigned c = 0; c < info.channels; ++c)
                    std::memcpy(&tail[start_word + i * info.channels + c],
                                frame->extended_data[c] + (take + i) * sizeof(std::int16_t), sizeof(std::int16_t));
        }
        output.decoded_frames += frames;
    }
    std::uint64_t receive(bool flushing) {
        std::uint64_t count = 0;
        for (;;) {
            check_cancel();
            const int rc = avcodec_receive_frame(codec, frame);
            check_cancel();
            if (rc == AVERROR_EOF) {
                if (!flushing) fail("decoder ended before flush");
                return count;
            }
            if (rc == AVERROR(EAGAIN)) {
                if (flushing) fail("decoder stalled after flush");
                return count;
            }
            if (rc < 0) native_fail("receive", rc);
            copy_frame();
            av_frame_unref(frame);
            ++count;
        }
    }
    void send(const AVPacket* pending) {
        for (;;) {
            check_cancel();
            const int rc = avcodec_send_packet(codec, pending);
            check_cancel();
            if (rc == AVERROR(EAGAIN)) {
                if (!receive(false)) fail("send/receive made no progress");
                continue;
            }
            if (rc < 0) native_fail(pending ? "send" : "flush", rc);
            return;
        }
    }
    WavPcm16 run() {
        open();
        for (;;) {
            check_cancel();
            const int rc = av_read_frame(format, packet);
            check_cancel();
            if (rc == AVERROR_EOF) break;
            if (rc < 0) native_fail("read", rc);
            if (packet->stream_index != 0 || packet->size <= 0 || packet->size > packet_bytes ||
                (packet->flags & AV_PKT_FLAG_CORRUPT))
                fail("invalid packet or packet byte limit");
            if (static_cast<std::uint64_t>(packet->size) > output.info.data_bytes - packet_total)
                fail("packet data exceeds admitted data");
            packet_total += static_cast<unsigned>(packet->size);
            send(packet);
            av_packet_unref(packet);
            (void)receive(false);
        }
        if (packet_total != output.info.data_bytes) fail("incomplete encoded data");
        send(nullptr);
        (void)receive(true);
        if (output.decoded_frames != output.info.capacity_frames) fail("incomplete decoded capacity");
        check_cancel();
        return std::move(output);
    }
};
}
#endif

namespace {
WavPcm16 decode(std::vector<std::uint8_t> bytes, const WavLimits& limits,
                std::stop_token stop, WavImaTail* result) {
    const auto info = inspect_wav(bytes, limits, stop);
#ifdef X3_AUDIO_WITH_FFMPEG
    mask_ancillary(bytes, stop);
    Decoder decoder(std::move(bytes), info, stop);
    WavImaTail tail;
    const auto extra = resident_ima_tail_words(info);
    if (result && extra) {
        tail.qualified = true;
        tail.size = *extra;
        decoder.tail = std::span(tail.words).first(tail.size);
    }
    auto pcm = decoder.run();
    if (result) *result = tail;
    return pcm;
#else
    (void)info;
    (void)result;
    throw std::runtime_error("WAV decode: unsupported (FFmpeg not configured)");
#endif
}
}

WavPcm16 decode_wav(std::vector<std::uint8_t> bytes, const WavLimits& limits, std::stop_token stop) {
    return decode(std::move(bytes), limits, stop, nullptr);
}

WavPcm16 decode_resident_wav(std::vector<std::uint8_t> bytes, const WavLimits& limits,
                            std::stop_token stop, WavImaTail& tail) {
    return decode(std::move(bytes), limits, stop, &tail);
}
}
