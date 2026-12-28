// SPDX-License-Identifier: MIT
#include "wav.hpp"
#include <algorithm>
#include <array>
#include <limits>
#include <stdexcept>
#include <string>

namespace x3::audio {
namespace {
[[noreturn]] void fail(const char* why) { throw std::runtime_error(std::string("WAV: ") + why); }
void cancelled(std::stop_token stop) { if (stop.stop_requested()) fail("cancelled"); }
std::uint16_t u16(std::span<const std::uint8_t> b, std::size_t p) {
    return static_cast<std::uint16_t>(std::uint16_t(b[p]) | (std::uint16_t(b[p + 1]) << 8));
}
std::uint32_t u32(std::span<const std::uint8_t> b, std::size_t p) {
    return std::uint32_t(b[p]) | (std::uint32_t(b[p + 1]) << 8) |
           (std::uint32_t(b[p + 2]) << 16) | (std::uint32_t(b[p + 3]) << 24);
}
bool tag(std::span<const std::uint8_t> b, std::size_t p, std::string_view name) {
    return std::equal(name.begin(), name.end(), b.begin() + p);
}
std::uint64_t multiply(std::uint64_t a, std::uint64_t b) {
    if (b && a > std::numeric_limits<std::uint64_t>::max() / b) fail("size arithmetic overflow");
    return a * b;
}
void parse_format(std::span<const std::uint8_t> f, WavInfo& out) {
    if (f.size() < 16) fail("short fmt");
    const auto code = u16(f, 0);
    out.channels = u16(f, 2);
    out.sample_rate = u32(f, 4);
    out.average_bytes_per_second = u32(f, 8);
    out.block_align = u16(f, 12);
    out.bits_per_sample = u16(f, 14);
    if (out.channels != 1 && out.channels != 2) fail("unsupported channel count");
    if (!out.block_align) fail("zero block alignment");
    const std::uint32_t c = out.channels, b = out.block_align;
    if (code == 1) {


        if (!(f.size() == 16 || (f.size() == 18 && u16(f, 16) == 0)))
            fail("unsupported PCM fmt extension");
        if (out.bits_per_sample != 8 && out.bits_per_sample != 16)
            fail("unsupported PCM bit width");
        if (b != c * out.bits_per_sample / 8) fail("PCM frame alignment mismatch");
        out.encoding = out.bits_per_sample == 8 ? WavEncoding::pcm_u8 : WavEncoding::pcm_s16le;
        out.samples_per_block = 1;
    } else if (code == 0x11) {
        if (f.size() != 20 || u16(f, 16) != 2 || out.bits_per_sample != 4)
            fail("unsupported IMA fmt");
        if (b < 4 * c || (b - 4 * c) % (4 * c)) fail("IMA block stripe alignment");
        const auto expected = 1 + 2 * (b - 4 * c) / c;
        out.samples_per_block = u16(f, 18);
        if (out.samples_per_block != expected) fail("IMA samples per block mismatch");
        out.encoding = WavEncoding::ima_adpcm;
    } else if (code == 2) {
        if (f.size() != 50 || u16(f, 16) != 32 || out.bits_per_sample != 4 || u16(f, 20) != 7)
            fail("unsupported MS ADPCM fmt");
        if (b < 7 * c) fail("short MS ADPCM block alignment");
        const auto expected = 2 + 2 * (b - 7 * c) / c;
        out.samples_per_block = u16(f, 18);
        if (out.samples_per_block != expected) fail("MS ADPCM samples per block mismatch");
        constexpr std::array<int,14> coefficients{256,0,512,-256,0,0,192,64,240,0,460,-208,392,-232};
        for (std::size_t i = 0; i < coefficients.size(); ++i)
            if (u16(f, 22 + 2 * i) != static_cast<std::uint16_t>(coefficients[i]))
                fail("unsupported MS ADPCM coefficients");
        out.encoding = WavEncoding::ms_adpcm;
    } else {
        fail("unsupported format tag");
    }
}
bool compressed(WavEncoding e) {
    return e == WavEncoding::ima_adpcm || e == WavEncoding::ms_adpcm;
}
std::uint64_t block_frames(std::size_t bytes, const WavInfo& info) {
    const std::size_t c = info.channels;
    if (info.encoding == WavEncoding::ima_adpcm) {
        if (bytes < 4 * c || (bytes - 4 * c) % (4 * c)) fail("incomplete IMA block stripe");
        return 1 + 8 * ((bytes - 4 * c) / (4 * c));
    }
    if (bytes < 7 * c) fail("incomplete MS ADPCM block header");
    return 2 + (2 * (bytes - 7 * c)) / c;
}
}

std::string_view wav_encoding_name(WavEncoding e) noexcept {
    switch (e) {
    case WavEncoding::pcm_u8: return "pcm_u8";
    case WavEncoding::pcm_s16le: return "pcm_s16le";
    case WavEncoding::ima_adpcm: return "adpcm_ima_wav";
    case WavEncoding::ms_adpcm: return "adpcm_ms";
    }
    return "unknown";
}

WavInfo inspect_wav(std::span<const std::uint8_t> bytes, const WavLimits& limits, std::stop_token stop) {
    cancelled(stop);
    if (bytes.size() > limits.max_input_bytes) fail("input byte limit");
    if (bytes.size() < 12 || !tag(bytes, 0, "RIFF") || !tag(bytes, 8, "WAVE"))
        fail("expected little-endian RIFF/WAVE");
    const std::uint64_t declared_end = std::uint64_t(u32(bytes, 4)) + 8;
    if (declared_end < 12 || declared_end > bytes.size()) fail("invalid outer RIFF length");
    const bool legacy_candidate = declared_end != bytes.size();
    if (legacy_candidate && (!limits.allow_legacy_smpl_riff_size || bytes.size() - declared_end != 68))
        fail("unsupported outer RIFF length mismatch");

    WavInfo out;
    out.input_bytes = bytes.size();
    bool have_fmt = false, have_data = false, have_fact = false;

    bool legacy_shape = true;
    for (std::size_t pos = 12; pos < bytes.size();) {
        cancelled(stop);
        if (out.chunk_count >= limits.max_chunks) fail("chunk count limit");
        ++out.chunk_count;
        if (bytes.size() - pos < 8) fail("truncated chunk header");
        const auto size = std::size_t(u32(bytes, pos + 4));
        const auto payload = pos + 8;
        if (size > bytes.size() - payload) fail("truncated chunk payload");
        const auto end = payload + size;


        const bool unpadded_data_eof = end == declared_end && end == bytes.size() &&
            tag(bytes, pos, "data");
        const auto pad = unpadded_data_eof ? 0U : size & 1U;
        if (pad > bytes.size() - end) fail("missing chunk padding");
        if (out.chunk_count == 1) legacy_shape &= tag(bytes,pos,"fmt ") && size == 16;
        else if (out.chunk_count == 2) legacy_shape &= tag(bytes,pos,"smpl") && size == 60;
        else if (out.chunk_count == 3) legacy_shape &= tag(bytes,pos,"data") && end == bytes.size();
        else legacy_shape = false;

        if (tag(bytes, pos, "fmt ")) {
            if (have_fmt) fail("duplicate fmt");
            if (have_data) fail("fmt must precede data");
            if (size > limits.max_fmt_bytes) fail("fmt byte limit");
            parse_format(bytes.subspan(payload,size),out);
            if (!out.sample_rate || out.sample_rate > limits.max_sample_rate) fail("sample rate limit");
            have_fmt = true;
        } else if (tag(bytes, pos, "data")) {
            if (!have_fmt) fail("data before fmt");
            if (have_data) fail("duplicate data");
            out.data_offset = payload;
            out.data_bytes = size;
            have_data = true;
        } else if (tag(bytes, pos, "fact")) {
            if (have_fact) fail("duplicate fact");
            if (size < 4) fail("short fact");
            out.fact_frames = u32(bytes,payload);
            have_fact = true;
        }
        pos = end + pad;
    }
    if (!have_fmt || !have_data) fail("missing fmt or data");
    if (legacy_candidate) {
        if (!legacy_shape || out.chunk_count != 3 || compressed(out.encoding))
            fail("unsupported legacy RIFF layout");
        out.legacy_smpl_riff_size = true;
    }
    if (!out.data_bytes) fail("empty data");
    const auto data = bytes.subspan(out.data_offset,out.data_bytes);
    if (!compressed(out.encoding)) {
        if (data.size() % out.block_align) fail("incomplete PCM frame");
        out.capacity_frames = data.size() / out.block_align;
        out.blocks = out.capacity_frames;
    } else {
        const auto full = data.size() / out.block_align;
        out.partial_block_bytes = data.size() % out.block_align;
        const auto tail_frames = out.partial_block_bytes ? block_frames(out.partial_block_bytes,out) : 0;
        const auto full_frames = multiply(full,out.samples_per_block);
        if (tail_frames > std::numeric_limits<std::uint64_t>::max() - full_frames) fail("size arithmetic overflow");
        out.capacity_frames = full_frames + tail_frames;
        out.blocks = full + (out.partial_block_bytes != 0);
    }
    if (out.capacity_frames > limits.max_frames) fail("capacity frame limit");
    out.capacity_pcm16_bytes = multiply(multiply(out.capacity_frames,out.channels),2);
    if (out.capacity_pcm16_bytes > limits.max_output_bytes ||
        out.capacity_pcm16_bytes > std::numeric_limits<std::size_t>::max())
        fail("capacity output byte limit");
    out.logical_frames = out.capacity_frames;
    if (out.fact_frames) {
        const auto fact = std::uint64_t(*out.fact_frames);
        if (!fact || fact > out.capacity_frames) fail("fact exceeds capacity or is zero");


        if (!compressed(out.encoding) && fact != out.capacity_frames)
            fail("PCM fact length mismatch");
        out.logical_frames = fact;
    }
    out.logical_pcm16_bytes = multiply(multiply(out.logical_frames,out.channels),2);



    if (compressed(out.encoding)) {
        for (std::size_t pos = 0; pos < data.size();) {
            cancelled(stop);
            const auto size = std::min<std::size_t>(out.block_align,data.size()-pos);
            (void)block_frames(size,out);
            for (std::size_t c = 0; c < out.channels; ++c) {
                if (out.encoding == WavEncoding::ima_adpcm) {
                    if (data[pos+4*c+2] > 88) fail("IMA initial index out of range");

                } else {
                    if (data[pos+c] >= 7) fail("MS ADPCM predictor out of range");
                    const auto delta = u16(data,pos+out.channels+2*c);
                    if (delta < 16 || delta > 32767) fail("unsupported MS ADPCM initial delta");
                }
            }
            pos += size;
        }
    }
    cancelled(stop);
    return out;
}
}
