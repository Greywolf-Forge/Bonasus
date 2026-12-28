// SPDX-License-Identifier: MIT
namespace {
x5_box native_box(const RECT &r) {
    return {int(r.left), int(r.top), int(r.right-r.left), int(r.bottom-r.top)};
}
struct MonitorList {
    std::vector<MONITORINFOEXW> monitors;
    std::exception_ptr error;
    static BOOL CALLBACK collect(HMONITOR monitor, HDC, LPRECT, LPARAM user) noexcept {
        auto &list = *reinterpret_cast<MonitorList *>(user);
        try {
            MONITORINFOEXW info{};
            info.cbSize = sizeof(info);
            if (!GetMonitorInfoW(monitor, &info)) x5pe::fail("GetMonitorInfoW");
            list.monitors.push_back(info);
            return TRUE;
        } catch (...) {
            list.error = std::current_exception();
            return FALSE;
        }
    }
    MonitorList() {
        BOOL ok = EnumDisplayMonitors(nullptr, nullptr, collect, reinterpret_cast<LPARAM>(this));
        if (error) std::rethrow_exception(error);
        require(ok && !monitors.empty(), "no active Windows displays");
    }
};
void output_info(const MONITORINFOEXW &info, x5_output &out) {
    out.box = native_box(info.rcMonitor);
    out.work_area = native_box(info.rcWork);
    out.primary = (info.dwFlags & MONITORINFOF_PRIMARY) != 0;
    int n = WideCharToMultiByte(CP_UTF8, WC_ERR_INVALID_CHARS, info.szDevice, -1, nullptr, 0, nullptr, nullptr);
    require(n>1, "invalid monitor name");
    out.name = static_cast<char *>(std::malloc(n));
    if (!out.name) throw std::bad_alloc();
    require(WideCharToMultiByte(CP_UTF8, WC_ERR_INVALID_CHARS, info.szDevice, -1, out.name, n, nullptr, nullptr) == n,
            "monitor name conversion failed");
    int attached = 0;
    for (DWORD i = 0;; ++i) {
        DISPLAY_DEVICEW child{};
        child.cb = sizeof(child);
        if (!EnumDisplayDevicesW(info.szDevice, i, &child, 0)) break;
        if (child.StateFlags & DISPLAY_DEVICE_ACTIVE) ++attached;
    }
    out.cloned = attached > 1;
    DEVMODEW mode{};
    mode.dmSize = sizeof(mode);
    require(EnumDisplaySettingsW(info.szDevice, ENUM_CURRENT_SETTINGS, &mode) &&
            mode.dmBitsPerPel == 32, "display requires 32-bit desktop format");
    const auto width = mode.dmPelsWidth, height = mode.dmPelsHeight;
    bool current = false;
    std::vector<x5_mode> modes;
    for (DWORD i = 0; EnumDisplaySettingsW(info.szDevice, i, &mode); ++i) {
        if (mode.dmBitsPerPel != 32) continue;
        require(mode.dmPelsWidth && mode.dmPelsHeight && mode.dmPelsWidth <= INT_MAX &&
                mode.dmPelsHeight <= INT_MAX, "invalid display dimensions");
        current |= mode.dmPelsWidth == width && mode.dmPelsHeight == height;
        x5_mode entry{int(mode.dmPelsWidth), int(mode.dmPelsHeight)};
        if (std::none_of(modes.begin(), modes.end(), [&](x5_mode m){return m.w == entry.w && m.h == entry.h;}))
            modes.push_back(entry);
    }
    require(current, "desktop resolution absent from Windows display modes");
    out.count = modes.size();
    out.modes = static_cast<x5_mode *>(std::calloc(out.count, sizeof(x5_mode)));
    if (!out.modes) throw std::bad_alloc();
    std::copy(modes.begin(), modes.end(), out.modes);
}
struct ClientDC {
    HWND hwnd;
    HDC dc;
    explicit ClientDC(HWND h) : hwnd(h), dc(GetDC(h)) {
        if (!dc) x5pe::fail("GetDC");
    }
    ~ClientDC() { ReleaseDC(hwnd, dc); }
};
}

extern "C" int x5_window_inventory_v1(x5_window *w, x5_inventory *out, x5_win_error *e) {
    *out = {};
    auto ok = attempt(e, [&] {
        MonitorList before;
        out->outputs = static_cast<x5_output *>(std::calloc(before.monitors.size(), sizeof(x5_output)));
        if (!out->outputs) throw std::bad_alloc();
        out->count = before.monitors.size();
        int primary = 0;
        for (size_t i = 0; i < out->count; ++i) {
            output_info(before.monitors[i], out->outputs[i]);
            primary += out->outputs[i].primary;
        }
        require(primary == 1, "expected one primary display");
        if (w) {
            auto client = w->extent();
            require(client.mapped, "game client is not visible");
            POINT pt{};
            if (!ClientToScreen(w->hwnd, &pt)) x5pe::fail("ClientToScreen");
            out->client = {int(pt.x), int(pt.y), client.width, client.height};
        } else {
            out->client = {GetSystemMetrics(SM_XVIRTUALSCREEN), GetSystemMetrics(SM_YVIRTUALSCREEN),
                           GetSystemMetrics(SM_CXVIRTUALSCREEN), GetSystemMetrics(SM_CYVIRTUALSCREEN)};
        }
        MonitorList after;
        require(before.monitors.size() == after.monitors.size() &&
                !std::memcmp(before.monitors.data(), after.monitors.data(), out->count * sizeof(MONITORINFOEXW)),
                "display topology changed during capture");
    });
    if (!ok) x5_window_inventory_free_v1(out);
    return ok;
}
extern "C" int x5_window_pixel_v1(x5_window *w, uint32_t *rgb, x5_win_error *e) {
    return attempt(e, [&] {
        auto a = w->extent();
        require(a.mapped && a.width > 0 && a.height > 0, "window is not visible");
        ClientDC source(w->hwnd);
        auto color = GetPixel(source.dc, a.width / 2, a.height / 2);
        require(color != CLR_INVALID, "cannot capture client pixel");
        *rgb = (GetRValue(color) << 16) | (GetGValue(color) << 8) | GetBValue(color);
    });
}
extern "C" int x5_window_capture(x5_window *w, unsigned char **rgba, int *width, int *height,
                                 x5_win_error *e) {
    return attempt(e, [&] {
        auto a = w->extent();
        require(a.mapped && a.width > 0 && a.height > 0, "window is not visible");
        ClientDC source(w->hwnd);
        auto drop_dc = [](HDC dc) { DeleteDC(dc); };
        std::unique_ptr<HDC__, decltype(drop_dc)> target(CreateCompatibleDC(source.dc), drop_dc);
        if (!target) x5pe::fail("CreateCompatibleDC");
        BITMAPINFO b{};
        b.bmiHeader.biSize = sizeof(BITMAPINFOHEADER);
        b.bmiHeader.biWidth = a.width;
        b.bmiHeader.biHeight = -a.height;
        b.bmiHeader.biPlanes = 1;
        b.bmiHeader.biBitCount = 32;
        void *bits{};
        auto drop_bitmap = [](HBITMAP image) { DeleteObject(image); };
        std::unique_ptr<HBITMAP__, decltype(drop_bitmap)> image(
            CreateDIBSection(source.dc, &b, DIB_RGB_COLORS, &bits, nullptr, 0), drop_bitmap);
        if (!image) x5pe::fail("CreateDIBSection");
        HGDIOBJ prev = SelectObject(target.get(), image.get());
        require(prev != nullptr && prev != HGDI_ERROR, "invalid capture target");
        BOOL copied = BitBlt(target.get(), 0, 0, a.width, a.height, source.dc, 0, 0, SRCCOPY);
        SelectObject(target.get(), prev);
        require(copied && GdiFlush(), "cannot capture Windows client");
        size_t bytes = size_t(a.width) * a.height * 4;
        auto raw = static_cast<unsigned char *>(bits);
        auto data = static_cast<unsigned char *>(std::malloc(bytes));
        if (!data) throw std::bad_alloc();
        for (size_t i=0; i<bytes; i+=4) {
            data[i] = raw[i+2]; data[i+1] = raw[i+1]; data[i+2] = raw[i]; data[i+3] = 255;
        }
        *rgba = data;
        *width = a.width;
        *height = a.height;
    });
}
