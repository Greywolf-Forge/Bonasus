#pragma once
#include "../gamecore/environment.hpp"
#include <stdexcept>

namespace x5xml {
enum class Contract { GlobalText, GlobalDefines, GlobalTypes, BasicInfos, OptionInfos, ArtDefines, PreMenu, Landscape, PostMenu };



class ReadContext {
    inline static thread_local ReadContext *active_{};
    const char *first_error_{};
    Contract contract_;
public:
    explicit ReadContext(Contract value) : contract_(value) {
        if (active_) throw std::runtime_error("nested SDK XML read");
        active_=this;
    }
    ~ReadContext() {active_=nullptr;}
    ReadContext(const ReadContext&)=delete;
    ReadContext& operator=(const ReadContext&)=delete;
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
class ReadScope final : public ReadContext {
    x5abi::SDKScope sdk_;
public:
    using ReadContext::ReadContext;
};
}
