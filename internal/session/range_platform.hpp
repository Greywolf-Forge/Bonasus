// SPDX-License-Identifier: MIT
#pragma once
#include "../gamecore/environment.hpp"
#include <cstdint>
#include <cstdlib>
#include <cstring>
#include <memory>
#include <stdexcept>
#include <string>
#include <vector>

extern "C" int x5_read_asset_v1(uintptr_t, char *, uint32_t, uint64_t, void **, uint64_t *);
extern "C" int x5_mod_file_v1(uintptr_t, char *);
extern "C" char *x5_mod_entries_v1(uintptr_t, char *, size_t *);

namespace x5platform {
class Files {
    uintptr_t owner_{};
    std::string assets_, cache_;
public:
    void bindRoots(uintptr_t token, const char* assets, const char* cache) {
        owner_ = token;
        assets_ = assets;
        cache_ = cache;
    }
protected:
    const char* resourceDirectory(bool writable) const {
        return writable ? cache_.c_str() : assets_.c_str();
    }
    bool readAsset(const char* path, std::vector<uint8_t>& bytes) const {
        void* data{};
        uint64_t length{};
        int status;
        {
            x5abi::HostCallback host;
            status = x5_read_asset_v1(owner_, const_cast<char*>(path), std::strlen(path),
                                      INT32_MAX, &data, &length);
        }
        std::unique_ptr<uint8_t,decltype(&std::free)> block(static_cast<uint8_t*>(data),std::free);
        bytes.clear();
        if (status != 1) return false;
        if (length) bytes.assign(block.get(), block.get() + length);
        return true;
    }
    bool hasModAsset(const char* path) const {
        x5abi::HostCallback host;
        return x5_mod_file_v1(owner_, const_cast<char*>(path));
    }
    void modEntries(const char* path, std::vector<std::pair<CvString,bool>>& entries) const {
        size_t length{};
        x5abi::HostCallback host;
        std::unique_ptr<char,decltype(&std::free)> raw(
            x5_mod_entries_v1(owner_,const_cast<char*>(path),&length),std::free);
        entries.clear();
        if (!raw) return;
        for (size_t pos=0; pos<length;) {
            const bool directory = raw.get()[pos++] == 'd';
            const char* name = raw.get() + pos;
            entries.emplace_back(name,directory);
            pos += std::strlen(name)+1;
        }
    }
};
}
