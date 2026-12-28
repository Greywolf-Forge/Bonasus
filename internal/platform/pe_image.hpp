// SPDX-License-Identifier: MIT
#pragma once
#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif
#ifndef NOMINMAX
#define NOMINMAX
#endif
#include <windows.h>
#include <cstdint>
#include <memory>
#include <string>
#include <system_error>
#include <vector>



namespace x5pe {
struct Identity { uint64_t volume, inode; };
[[noreturn]] inline void fail(const char *action) {
    throw std::system_error(GetLastError(), std::system_category(), action);
}
inline std::wstring path_for(HANDLE file) {
    std::vector<wchar_t> path(256);
    for (;;) {
        DWORD n = GetFinalPathNameByHandleW(file, path.data(), path.size(), FILE_NAME_NORMALIZED);
        if (!n) fail("GetFinalPathNameByHandleW");
        if (n < path.size()) return {path.data(), n};
        path.resize(n + 1);
    }
}
inline Identity identity(HANDLE file) {
    BY_HANDLE_FILE_INFORMATION info{};
    if (!GetFileInformationByHandle(file, &info)) fail("GetFileInformationByHandle");
    return {info.dwVolumeSerialNumber,
            (uint64_t(info.nFileIndexHigh) << 32) | info.nFileIndexLow};
}
inline void *image_base(void *address) {
    MEMORY_BASIC_INFORMATION region{};
    if (!address || !VirtualQuery(address, &region, sizeof region) ||
        region.Type != MEM_IMAGE || region.State != MEM_COMMIT) return nullptr;
    return region.AllocationBase;
}
inline std::wstring module_path(void *address) {
    auto base=image_base(address);
    if (!base) throw std::runtime_error("missing module mapping");
    std::vector<wchar_t> path(256);
    for (;;) {
        DWORD n = GetModuleFileNameW(static_cast<HMODULE>(base), path.data(), path.size());
        if (!n) fail("GetModuleFileNameW");
        if (n < path.size()) return {path.data(), n};
        path.resize(path.size() * 2);
    }
}
inline Identity mapping_for(void *address, uintptr_t fd) {
    MEMORY_BASIC_INFORMATION region{};
    if (!VirtualQuery(address, &region, sizeof region) || region.Type != MEM_IMAGE ||
        region.State != MEM_COMMIT || !(region.Protect & (PAGE_EXECUTE | PAGE_EXECUTE_READ |
            PAGE_EXECUTE_READWRITE | PAGE_EXECUTE_WRITECOPY)))
        throw std::runtime_error("PE export outside executable image");
    auto path = module_path(address);
    HANDLE file = CreateFileW(path.data(), GENERIC_READ, FILE_SHARE_READ, nullptr,
                              OPEN_EXISTING, FILE_ATTRIBUTE_NORMAL, nullptr);
    if (file == INVALID_HANDLE_VALUE) fail("open mapped PE");
    struct Guard { HANDLE h; ~Guard() { CloseHandle(h); } } guard{file};
    auto mapped = identity(file);
    auto pinned = identity(reinterpret_cast<HANDLE>(fd));
    if (!mapped.inode || mapped.volume != pinned.volume || mapped.inode != pinned.inode)
        throw std::runtime_error("mapped PE has a foreign file identity");
    return mapped;
}

inline void *load(uintptr_t fd, const char *entry) {
    auto path = path_for(reinterpret_cast<HANDLE>(fd));
    auto release = [](HMODULE h){FreeLibrary(h);};
    std::unique_ptr<HINSTANCE__, decltype(release)> image(LoadLibraryExW(path.c_str(), nullptr, LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR |
                                  LOAD_LIBRARY_SEARCH_APPLICATION_DIR | LOAD_LIBRARY_SEARCH_SYSTEM32), release);
    if (!image) fail("LoadLibraryExW");
    auto address = reinterpret_cast<void *>(GetProcAddress(image.get(), entry));
    if (image_base(address) != image.get())
        throw std::runtime_error(std::string("missing or forwarded PE export ") + entry);
    mapping_for(address, fd);
    return image.release();
}
}
