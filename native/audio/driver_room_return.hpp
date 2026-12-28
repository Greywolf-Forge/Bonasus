// SPDX-License-Identifier: MIT
#pragma once
#include "audio/software_room.hpp"
#include <span>

namespace x3::audio::native_detail {



class DriverRoomReturn {
public:
    using Stereo = std::array<float, 2>;
    static constexpr float minimum_send = .0001f;
    static constexpr float center_pan = .8122522234916687f;



    static float mono_wet_gain(double volume,float wet,float preset) noexcept {
        const double room=double(wet)*preset;
        const double send=volume*room;
        if(send<minimum_send)return 0.f;
        const double scaled=std::min(2048.0,send*2048.0);
        const auto whole=static_cast<unsigned>(scaled);
        const auto word=whole+static_cast<unsigned>(scaled>whole || (whole&1U));

        return static_cast<float>(double(word)*center_pan/(2048.0*room));
    }

    DriverRoomReturn(RoomParameters parameters, std::uint32_t driver_rate,
                     std::uint32_t mix_rate, std::size_t block_capacity,
                     std::uint64_t now_ms)
        : parameters_(parameters), room_(parameters, driver_rate, mix_rate),
          mono_(block_capacity), horizon_ms_(100 + static_cast<std::uint64_t>(
              std::lround(1000.0 * (double(parameters.decay_seconds) + parameters.predelay_seconds)))) {
        if (block_capacity == 0) throw std::invalid_argument("Invalid room mix buffer");
        start_sample(1.0f, now_ms);
    }

    void start_sample(float sample_wet, std::uint64_t now_ms) noexcept {
        if (sample_wet > minimum_send && parameters_.send > minimum_send &&
            parameters_.decay_seconds > minimum_send) {
            active_ = true;
            deadline_ms_ = now_ms + horizon_ms_;
        }
    }

    void begin_block(std::size_t frames, std::uint64_t now_ms) {
        if (open_ || frames == 0 || frames > mono_.size())
            throw std::logic_error("Invalid room mix block");
        frames_ = frames;
        open_ = true;
        if (active_ && now_ms >= deadline_ms_) active_ = false;
        std::fill_n(mono_.begin(), frames_, 0.0f);
    }




    void mix_send(std::span<const Stereo> input, float effective_send,
                  float source_wet, float sum_scale, std::uint64_t now_ms) {
        if (!open_ || input.size() != frames_) throw std::logic_error("Unmatched room send");
        if (!active_ || !(effective_send >= minimum_send)) return;
        deadline_ms_ = std::max(deadline_ms_, now_ms + horizon_ms_);
        for (std::size_t i = 0; i < frames_; ++i)
            mono_[i] += (input[i][0] + input[i][1]) * sum_scale * source_wet;
    }



    void finish_block(std::span<Stereo> destination) {
        if (!open_ || destination.size() != frames_) throw std::logic_error("Unmatched room return");
        if (active_) {
            for (std::size_t i = 0; i < frames_; ++i) {
                const auto wet = room_.process(mono_[i]);
                destination[i][0] += wet[0];
                destination[i][1] += wet[1];
            }
        }
        open_ = false;
    }

    [[nodiscard]] bool active() const noexcept { return active_; }
    [[nodiscard]] std::uint64_t deadline_ms() const noexcept { return deadline_ms_; }
    void discard_unconsumed_block() noexcept { open_=false; }
private:
    RoomParameters parameters_;
    SoftwareRoom room_;
    std::vector<float> mono_;
    std::uint64_t horizon_ms_{}, deadline_ms_{};
    std::size_t frames_{};
    bool active_{}, open_{};
};

}
