// SPDX-License-Identifier: MIT
#pragma once
#include <algorithm>
#include <array>
#include <cmath>
#include <cstddef>
#include <cstdint>
#include <numbers>
#include <optional>
#include <stdexcept>
#include <vector>

namespace x3::audio::native_detail {

struct RoomParameters {
    float send, decay_seconds, damping, predelay_seconds;
    bool operator==(const RoomParameters&) const = default;

    [[nodiscard]] std::uint64_t tail_limit_frames(std::uint32_t mix_rate) const noexcept {


        const double seconds=std::max(5.0,static_cast<double>(predelay_seconds)+2.0*decay_seconds);
        return static_cast<std::uint64_t>(std::ceil(seconds*mix_rate));
    }
};


inline std::optional<RoomParameters> software_room_preset(std::size_t index) noexcept {
    static constexpr std::array<RoomParameters,26> presets{{
        {0.0f, 1.493f, 0.5f, 0.011f},
        {0.25f, 0.1f, 0.1f, 0.002f},
        {0.417f, 0.4f, 0.666f, 0.003f},
        {0.75f, 1.499f, 0.166f, 0.011f},
        {0.208f, 0.478f, 0.1f, 0.004f},
        {0.3f, 2.309f, 0.68f, 0.017f},
        {0.403f, 4.279f, 0.5f, 0.03f},
        {0.5f, 3.961f, 0.5f, 0.029f},
        {0.5f, 2.886f, 1.304f, 0.022f},
        {0.361f, 7.284f, 0.332f, 0.03f},
        {0.5f, 10.0f, 0.3f, 0.03f},
        {0.153f, 0.259f, 0.55f, 0.03f},
        {0.361f, 1.493f, 0.5f, 0.011f},
        {0.444f, 2.697f, 0.638f, 0.02f},
        {0.25f, 1.752f, 0.776f, 0.011f},
        {0.111f, 3.145f, 0.472f, 0.088f},
        {0.111f, 2.767f, 0.224f, 0.011f},
        {0.2f, 0.8f, 0.2f, 0.3f},
        {0.55f, 3.0f, 0.55f, 0.043f},
        {0.12f, 0.8f, 0.18f, 0.1f},
        {0.208f, 1.652f, 1.5f, 0.012f},
        {0.652f, 2.886f, 0.25f, 0.021f},
        {1.0f, 1.499f, 0.1f, 0.011f},
        {0.875f, 8.392f, 1.388f, 0.011f},
        {0.139f, 10.0f, 1.5f, 0.011f},
        {0.486f, 7.563f, 2.5f, 0.011f},
    }};
    if (index >= presets.size()) return std::nullopt;
    return presets[index];
}



class SoftwareRoom final {
    class Delay {
        std::vector<float> frames;
        std::size_t cursor{};
    public:
        void resize(std::size_t count) { frames.resize(std::max<std::size_t>(1,count)); }
        void add_tail(const Delay& source) noexcept {

            std::size_t dst=cursor, src=source.cursor;
            for(std::size_t left=frames.size();left;) {
                const auto count=std::min({left,frames.size()-dst,source.frames.size()-src});
                for(std::size_t i=0;i<count;++i) frames[dst+i]+=source.frames[src+i];
                left-=count;
                dst+=count; if(dst==frames.size())dst=0;
                src+=count; if(src==source.frames.size())src=0;
            }
        }
        float read() const noexcept { return frames[cursor]; }
        void write(float value) noexcept {
            frames[cursor]=value;
            if (++cursor==frames.size()) cursor=0;
        }
    };
    struct Comb { Delay line; float feedback{}; };
    struct FilterState { float x1{},x2{},y1{},y2{}; };
    Delay predelay;
    std::array<Comb,4> combs;
    std::array<Delay,2> diffusers;
    std::vector<FilterState> filters;
    std::size_t phase{};
    float b0{},a1{},a2{},send{};
    bool use_predelay{}, use_filter{};

    static float diffuse(Delay& line,float sample) noexcept {
        constexpr float feedback=.7f;
        const float tap=line.read();
        const float output=feedback*sample-tap;
        line.write(sample-feedback*output);
        return output;
    }
public:
    SoftwareRoom(RoomParameters room,std::uint32_t source_rate,std::uint32_t mix_rate) {
        if (!source_rate || !mix_rate || !std::isfinite(room.decay_seconds) || room.decay_seconds<=0 ||
            !(room.damping>=0 && room.damping<4) || !(room.send>=0 && room.send<=1) ||
            !(room.predelay_seconds>=0 && room.predelay_seconds<=1))
            throw std::invalid_argument("Invalid source audio room");




        const auto count=[=](float seconds) {
            return static_cast<std::size_t>(std::lround(std::lround(static_cast<double>(seconds)*source_rate)*
                    static_cast<double>(mix_rate)/source_rate));
        };
        const auto pre=count(room.predelay_seconds);
        use_predelay=pre!=0;
        predelay.resize(pre);
        constexpr std::array periods{.0297f,.0371f,.0411f,.0437f};
        for (std::size_t i=0;i<combs.size();++i) {
            combs[i].line.resize(count(periods[i]));
            combs[i].feedback=static_cast<float>(std::pow(.001,static_cast<double>(periods[i])/room.decay_seconds));
        }
        diffusers[0].resize(count(.005f));
        diffusers[1].resize(count(.0017f));


        const auto ratio=mix_rate/source_rate;
        const std::uint32_t phases=mix_rate%source_rate==0 && ratio<=8 ? ratio : 1;
        filters.resize(phases);
        use_filter=room.damping>.0001f;
        const double cutoff=std::min(.49,room.damping*.125*source_rate*phases/mix_rate);
        const double k=std::tan(std::numbers::pi*cutoff);
        const double norm=1+std::numbers::sqrt2*k+k*k;
        b0=static_cast<float>(k*k/norm);
        a1=static_cast<float>(2*(1-k*k)/norm);
        a2=static_cast<float>(-(1-std::numbers::sqrt2*k+k*k)/norm);
        send=.4351f*room.send;
    }


    void add_tail(const SoftwareRoom& source) noexcept {
        predelay.add_tail(source.predelay);
        for(std::size_t i=0;i<combs.size();++i) combs[i].line.add_tail(source.combs[i].line);
        for(std::size_t i=0;i<diffusers.size();++i) diffusers[i].add_tail(source.diffusers[i]);
        for(std::size_t i=0;i<filters.size();++i) {
            auto& dst=filters[(phase+i)%filters.size()];
            const auto& src=source.filters[(source.phase+i)%filters.size()];
            dst.x1+=src.x1; dst.x2+=src.x2;
            dst.y1+=src.y1; dst.y2+=src.y2;
        }
    }
    std::array<float,2> process(float mono) noexcept {
        if (use_predelay) {
            const float tap=predelay.read();predelay.write(mono);mono=tap;
        }
        if (use_filter) {
            auto& s=filters[phase];
            const float y=b0*(mono+2*s.x1+s.x2)+a1*s.y1+a2*s.y2;
            s.x2=s.x1;s.x1=mono;s.y2=s.y1;s.y1=y;
            mono=y;
            if (++phase==filters.size()) phase=0;
        }
        float reflections=0;
        for (auto& comb:combs) {
            const float tap=comb.line.read();
            comb.line.write(mono+comb.feedback*tap);
            reflections+=tap;
        }
        const float first=diffuse(diffusers[0],reflections);
        const float second=diffuse(diffusers[1],first);
        return {send*second,send*(second-.28f*first)};
    }
};

}
