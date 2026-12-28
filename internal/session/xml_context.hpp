#pragma once
#include "../gamecore/environment.hpp"
#include <stdexcept>

namespace x5xml {
enum class Contract { GlobalText, GlobalDefines, GlobalTypes, BasicInfos, OptionInfos, ArtDefines, PreMenu, Landscape, PostMenu };



class ReadScope {
    inline static thread_local ReadScope *active_{};
    x5abi::SDKScope sdk_;
    const char *first_error_{};
    Contract contract_;
public:
    explicit ReadScope(Contract value) : contract_(value) {
        if (active_) throw std::runtime_error("nested SDK XML read");
        active_=this;
    }
    ~ReadScope() {active_=nullptr;}
    ReadScope(const ReadScope&)=delete;
    ReadScope& operator=(const ReadScope&)=delete;
    static bool allows(Contract contract) noexcept {
        return active_ && active_->contract_==contract;
    }
    static void reject(const char *reason) {
        if (!active_) throw std::runtime_error(reason);
        if (!active_->first_error_) active_->first_error_=reason;
    }
    void check() const {
        if (first_error_) throw std::runtime_error(first_error_);
    }
};
}
