#pragma once
#include <cfenv>
#include <cstdint>
#include <cstdlib>
#if defined(__x86_64__)
#include "fpu_amd64.hpp"
#else
#error "SDK device precision is unqualified on this architecture"
#endif

namespace x5abi {
#ifdef X5_SHARED_SDK_SCOPE
extern "C" const fenv_t **x5_host_fenv_slot();
#else
inline const fenv_t **x5_host_fenv_slot() noexcept {
    static thread_local const fenv_t *active;
    return &active;
}
#endif

class Environment {
    fenv_t saved_;
public:
    Environment() noexcept { if (fegetenv(&saved_) != 0) std::abort(); }
    const fenv_t *snapshot() const noexcept { return &saved_; }
    void restore() const noexcept { if (fesetenv(&saved_) != 0) std::abort(); }
    ~Environment() { restore(); }
    Environment(const Environment&) = delete;
    Environment& operator=(const Environment&) = delete;
};



class SDKScope {
    const fenv_t **slot_{x5_host_fenv_slot()};
    const fenv_t *previous_{*slot_};
public:
    Environment host;
    SDKScope() noexcept {
        enter_device_precision();
        *slot_ = host.snapshot();
    }
    ~SDKScope() { *slot_ = previous_; }
    static void restoreHost() noexcept {
        const auto *saved = *x5_host_fenv_slot();
        if (!saved || fesetenv(saved) != 0) std::abort();
    }
};

class HostCallback {
    Environment sdk_;
public:
    HostCallback() noexcept { SDKScope::restoreHost(); }
};
}
