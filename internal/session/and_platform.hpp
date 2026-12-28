// SPDX-License-Identifier: MIT
#pragma once
#include "rom_platform_contract.h"
#include "rom_asset_reader_contract.h"
#include "../gamecore/sdk_symbol.hpp"
#include <cstdlib>

extern "C" int x5_read_asset_v1(uintptr_t, char *, uint32_t, uint64_t, void **, uint64_t *);
namespace x5platform {
struct Owner {
    uintptr_t token;
    static int read(void *context, const char *path, uint32_t length, uint64_t limit,
                    void *sink, CvRomCopyAssetV1 copy) noexcept {
        void *bytes{};
        uint64_t count{};
        int status;
        {
            x5abi::HostCallback host;
            status = x5_read_asset_v1(static_cast<Owner*>(context)->token,
                    const_cast<char*>(path),length,limit,&bytes,&count);
        }
        if (status != 1) return status;
        const int copied = copy(sink,static_cast<uint8_t*>(bytes),count);
        std::free(bytes);
        return copied == 1 ? 1 : -1;
    }
    void bind(void *module, void *base, const char *root, const char *cache) {
        const CvRomPlatformV1 platform{CV_ROM_PLATFORM_VERSION_1,sizeof(CvRomPlatformV1),
            0,0,root,cache,nullptr,nullptr};
        const CvRomAssetReaderV1 reader{CV_ROM_ASSET_READER_VERSION_1,sizeof(CvRomAssetReaderV1),
            CV_ROM_ASSET_PATH_ASCII_V1,0,this,&read};
        if (x5abi::sdk_symbol<CvRomBindPlatformV1>(module,base,"cv_rom_bind_platform_v1")(&platform) != 1)
            throw std::runtime_error("SDK rejected asset and cache roots");
        if (x5abi::sdk_symbol<CvRomBindAssetReaderV1>(module,base,"cv_rom_bind_asset_reader_v1")(&reader) != 1)
            throw std::runtime_error("SDK rejected raw VFS reader");
    }
};
}
