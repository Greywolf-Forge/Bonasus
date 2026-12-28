#pragma once
#include "init_save.h"
#include "../gamecore/environment.hpp"
#include "CvGameCoreDLL.h"
#include "FDataStreamBase.h"
#include "../gamecore/stream.hpp"
#include <cstring>
#include <cwchar>
#include <limits>
#include <stdexcept>

namespace x5save {
class Output final : public x5abi::Stream {
    uintptr_t owner_;
    void unsupported() override { throw std::runtime_error("unexpected SDK save output method"); }
    void transfer(void *p, size_t bytes, bool writing, bool booleans) override {
        if (!writing)
            unsupported();
        x5abi::HostCallback host;
        if (!x5_write_save_bytes(owner_, p, bytes, booleans))
            throw std::runtime_error("SDK save primitive write failed");
    }
    template <class T> unsigned field(const T *value, size_t count) {
        x5abi::HostCallback host;
        uint32_t units{};
        if (!x5_write_save_text(owner_, const_cast<T *>(value), count, std::is_same_v<T, wchar_t>,
                                &units))
            throw std::runtime_error("SDK save text write failed");
        return units;
    }
    template <class S> unsigned strings(int count, const S *values) {
        if (count < 0 || (count && !values))
            unsupported();
        uint64_t total{};
        for (int i = 0; i < count; ++i)
            total += field(values[i].data(), values[i].size());
        if (total > std::numeric_limits<unsigned>::max())
            throw std::runtime_error("SDK string array wire length overflow");
        return static_cast<unsigned>(total);
    }

  public:
    explicit Output(uintptr_t owner) : owner_(owner) {}
    unsigned WriteString(const std::string &s) override { return field(s.data(), s.size()); }
    unsigned WriteString(const std::wstring &s) override { return field(s.data(), s.size()); }
    unsigned WriteString(const char *s) override { return field(s, s ? std::strlen(s) : 0); }
    unsigned WriteString(const wchar_t *s) override { return field(s, s ? std::wcslen(s) : 0); }
    unsigned WriteString(int n, std::string arr[]) override { return strings(n, arr); }
    unsigned WriteString(int n, std::wstring arr[]) override { return strings(n, arr); }
};
}
