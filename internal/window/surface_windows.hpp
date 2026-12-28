// SPDX-License-Identifier: MIT
#pragma once
#include "../platform/pe_image.hpp"
#include <commctrl.h>
#include <GL/gl.h>
#include <GL/glext.h>
#include <exception>
#include <limits>
#include <utility>
#ifdef near
#undef near
#undef far
#endif
#ifdef small
#undef small
#endif
#ifdef interface
#undef interface
#endif

namespace {
constexpr auto display_driver = "windows";
struct Directory {
    std::vector<wchar_t> path;
    Directory() {
        for (;;) {
            DWORD n = GetCurrentDirectoryW(0, nullptr);
            if (!n) x5pe::fail("GetCurrentDirectoryW");
            path.resize(n);
            DWORD used = GetCurrentDirectoryW(n, path.data());
            if (!used) x5pe::fail("GetCurrentDirectoryW");
            if (used < n) break;
        }
    }
    ~Directory() {
        if (!SetCurrentDirectoryW(path.data())) std::abort();
    }
};

void *open_vulkan() {
    return LoadLibraryExW(L"vulkan-1.dll", nullptr, LOAD_LIBRARY_SEARCH_SYSTEM32);
}
void close_library(void *library) { FreeLibrary(static_cast<HMODULE>(library)); }
void *library_symbol(void *library, const char *name) {
    return reinterpret_cast<void *>(GetProcAddress(static_cast<HMODULE>(library), name));
}
void *open_provider(x5_library_file file) {
    return x5pe::load(file, "libgodot_create_godot_instance");
}
void preflight_surface(bool compatibility) {
    auto library = compatibility
        ? LoadLibraryExW(L"opengl32.dll", nullptr, LOAD_LIBRARY_SEARCH_SYSTEM32)
        : open_vulkan();
    if (!library) x5pe::fail(compatibility ? "open Windows OpenGL" : "open Windows Vulkan");
    close_library(library);
}
auto gl_symbol(const char *name) {
    auto ptr = wglGetProcAddress(name);
    uintptr_t n = reinterpret_cast<uintptr_t>(ptr);
    return n <= 3 || n == UINTPTR_MAX ? nullptr : ptr;
}
}



struct NativeSurface {
    HWND hwnd{};
    template<class Owner> void attach(Owner &w) {
        hwnd = reinterpret_cast<HWND>(w.handle(1));
        require(attached() && GetWindowThreadProcessId(hwnd, nullptr) == GetCurrentThreadId(),
                "LibGodot HWND is not owned by the presentation thread");
    }
    void detach();
    bool attached() const { return hwnd && IsWindow(hwnd); }
    bool owns_gl(uint64_t context) const {
        return wglGetCurrentContext() == reinterpret_cast<HGLRC>(context) &&
               WindowFromDC(wglGetCurrentDC()) == hwnd;
    }
    struct Extent { int width, height; bool mapped; };
    Extent extent() const {
        RECT client{};
        if (!GetClientRect(hwnd, &client)) x5pe::fail("GetClientRect");



        RECT region{};
        int kind = GetWindowRgnBox(hwnd, &region);
        if (kind != ERROR && !IsIconic(hwnd)) {
            require(kind == SIMPLEREGION, "nonrectangular application window");
            RECT outer{}, visible{};
            POINT origin{};
            if (!GetWindowRect(hwnd, &outer) || !ClientToScreen(hwnd, &origin))
                x5pe::fail("measure clipped client");
            OffsetRect(&region, outer.left - origin.x, outer.top - origin.y);
            require(IntersectRect(&visible, &client, &region) &&
                    visible.left == client.left && visible.top == client.top,
                    "invalid client clipping origin");
            client = visible;
        }
        return {int(client.right - client.left), int(client.bottom - client.top),
                IsWindowVisible(hwnd) && !IsIconic(hwnd)};
    }
    void frame(int32_t *extents, int32_t *client) const {
        RECT outer{};
        POINT origin{};
        auto area = extent();
        if (!GetWindowRect(hwnd, &outer) || !ClientToScreen(hwnd, &origin))
            x5pe::fail("measure native window frame");
        extents[0] = origin.x - outer.left;
        extents[1] = outer.right - origin.x - area.width;
        extents[2] = origin.y - outer.top;
        extents[3] = outer.bottom - origin.y - area.height;
        client[0] = origin.x;
        client[1] = origin.y;
    }

    struct Cursor;
    std::unordered_map<uint32_t, std::shared_ptr<Cursor>> cursors;
    uint32_t selected = 0;
    bool hidden = false, tracking = false;
    UINT_PTR timer = 0;
    ULONGLONG animation_start = 0;
    void update_cursor();
    static LRESULT CALLBACK cursor_proc(HWND, UINT, WPARAM, LPARAM, UINT_PTR, DWORD_PTR);
};
