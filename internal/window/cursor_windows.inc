// SPDX-License-Identifier: MIT



#include "cursor.h"
namespace {
struct CursorBitmaps {
    HBITMAP color{}, mask{};
    ~CursorBitmaps() {
        if (color) DeleteObject(color);
        if (mask) DeleteObject(mask);
    }
};
BITMAPINFO cursor_bitmap(int width, int height) {
    BITMAPINFO b{};
    b.bmiHeader.biSize = sizeof(BITMAPINFOHEADER);
    b.bmiHeader.biWidth = width;
    b.bmiHeader.biHeight = -height;
    b.bmiHeader.biPlanes = 1;
    b.bmiHeader.biBitCount = 32;
    return b;
}
bool cursor_inside(HWND hwnd, POINT pt) {
    if (WindowFromPoint(pt) != hwnd || !ScreenToClient(hwnd, &pt)) return false;
    RECT rect{};
    return GetClientRect(hwnd, &rect) && PtInRect(&rect, pt);
}
}
struct NativeSurface::Cursor {
    struct Image {
        HCURSOR handle{};
        ~Image() { if (handle) DestroyCursor(handle); }
    };
    std::shared_ptr<Image> image;
    std::vector<std::shared_ptr<Image>> frames;
    std::vector<uint64_t> ends;
    HCURSOR at(uint64_t ms) const {
        if (ends.empty()) return image->handle;
        size_t i = std::upper_bound(ends.begin(), ends.end(), ms % ends.back()) - ends.begin();
        return frames[i]->handle;
    }
};
void NativeSurface::update_cursor() {
    POINT pt{};
    if (!GetCursorPos(&pt) || !cursor_inside(hwnd, pt)) return;
    if (hidden) {
        SetCursor(nullptr);
    } else if (auto c = cursors.find(selected); c != cursors.end()) {
        auto handle = c->second->at(GetTickCount64() - animation_start);
        if (GetCursor() != handle) SetCursor(handle);
    }
}
LRESULT CALLBACK NativeSurface::cursor_proc(HWND h, UINT msg, WPARAM wp, LPARAM lp,
                                            UINT_PTR id, DWORD_PTR user) {
    auto self = reinterpret_cast<NativeSurface *>(user);
    if (msg == WM_NCDESTROY) {
        self->detach();
    } else if (msg == WM_TIMER && self->timer && wp == self->timer) {
        self->update_cursor();
        return 0;
    } else if (msg == WM_SETCURSOR && LOWORD(lp) == HTCLIENT &&
               (self->selected || self->hidden)) {
        self->update_cursor();
        return TRUE;
    }
    return DefSubclassProc(h, msg, wp, lp);
}
void NativeSurface::detach() {
    if (timer) KillTimer(hwnd, timer);
    if (tracking) RemoveWindowSubclass(hwnd, cursor_proc, reinterpret_cast<UINT_PTR>(this));
    timer = 0;
    tracking = false;
}
extern "C" int x5_cursor_image(x5_window *w, int width, int height, int xhot, int yhot,
        const uint32_t *pixels, uint64_t *out, x5_win_error *e) {
    return attempt(e, [&] {
        require(width>0 && height>0 && xhot>=0 && yhot>=0 && xhot<width && yhot<height &&
                pixels && out, "invalid native cursor");
        void *bits{};
        auto b = cursor_bitmap(width, height);
        CursorBitmaps maps;
        maps.color = CreateDIBSection(nullptr, &b, DIB_RGB_COLORS, &bits, nullptr, 0);
        if (!maps.color) x5pe::fail("create cursor color bitmap");
        std::memcpy(bits, pixels, size_t(width) * height * 4);
        std::vector<uint16_t> mask(((size_t(width)+15)/16)*height, 0);
        maps.mask = CreateBitmap(width, height, 1, 1, mask.data());
        if (!maps.mask) x5pe::fail("create cursor mask");
        ICONINFO info{FALSE, DWORD(xhot), DWORD(yhot), maps.mask, maps.color};
        auto cursor = std::make_shared<NativeSurface::Cursor>();
        cursor->image = std::make_shared<NativeSurface::Cursor::Image>();
        cursor->image->handle = CreateIconIndirect(&info);
        if (!cursor->image->handle) x5pe::fail("CreateIconIndirect");
        auto key = reinterpret_cast<uintptr_t>(cursor->image->handle);
        require(key <= UINT32_MAX && w->cursors.emplace(uint32_t(key), cursor).second,
                "invalid or duplicate Windows cursor handle");
        *out = key;
    });
}
extern "C" int x5_cursor_sequence(x5_window *w, const uint64_t *ids, const uint32_t *ms,
                                  int count, const char *, uint64_t *out, x5_win_error *e) {
    return attempt(e, [&] {
        require(count > 0 && ids && ms && out, "missing cursor frames");
        auto &sequence = *w->cursors.at(ids[0]);
        if (count > 1) {
            uint64_t sum = 0;
            for (int i = 0; i < count; ++i) {
                require(ms[i] && ids[i] <= UINT32_MAX, "invalid cursor timing");
                sequence.frames.push_back(w->cursors.at(ids[i])->image);
                sequence.ends.push_back(sum += ms[i]);
            }
        }
        *out = ids[0];
    });
}
extern "C" int x5_cursor_define(x5_window *w, uint64_t cursor, x5_win_error *e) {
    return attempt(e, [&] {
        require(w->attached() && cursor <= UINT32_MAX && (!cursor || w->cursors.count(cursor)),
                "cursor belongs to a different window");
        auto key = reinterpret_cast<UINT_PTR>(static_cast<NativeSurface *>(w));
        if (!w->tracking) {
            require(SetWindowSubclass(w->hwnd, NativeSurface::cursor_proc, key, key),
                    "cannot observe native cursor updates");
            w->tracking = true;
        }
        if (cursor && !w->cursors.at(cursor)->ends.empty()) {
            auto t = SetTimer(w->hwnd, key, USER_TIMER_MINIMUM, nullptr);
            if (!t) x5pe::fail("start animated cursor");
            w->timer = t;
        } else if (w->timer) {
            require(KillTimer(w->hwnd, w->timer), "cannot retire cursor timer");
            w->timer = 0;
        }
        w->selected = uint32_t(cursor);
        w->animation_start = GetTickCount64();
        if (cursor || w->hidden) w->update_cursor();
        else {
            POINT pt{};
            if (GetCursorPos(&pt) && cursor_inside(w->hwnd, pt))
                SendMessageW(w->hwnd, WM_SETCURSOR, WPARAM(w->hwnd), MAKELPARAM(HTCLIENT, WM_MOUSEMOVE));
        }
    });
}
extern "C" int x5_cursor_hidden(x5_window *w, int hidden, x5_win_error *e) {
    return attempt(e, [&] {
        require(w->attached(), "cursor lost native client");
        w->hidden = hidden != 0;
        w->update_cursor();
    });
}
extern "C" int x5_cursor_free(x5_window *w, uint64_t id) {
    if (!id || id > UINT32_MAX || w->selected == id) return 0;
    auto it = w->cursors.find(uint32_t(id));
    if (it == w->cursors.end()) return 0;
    auto &c = *it->second;
    c.frames.clear();
    c.ends.clear();
    if (c.image.use_count() == 1) {
        if (!DestroyCursor(c.image->handle)) return 0;
        c.image->handle = nullptr;
    }
    w->cursors.erase(it);
    return 1;
}
extern "C" int x5_cursor_read(x5_window *w, x5_cursor_reading *out, x5_win_error *e) {
    *out = {};
    return attempt(e, [&] {
        CURSORINFO c{};
        c.cbSize = sizeof(c);
        if (!GetCursorInfo(&c)) x5pe::fail("GetCursorInfo");
        if (!(c.flags & CURSOR_SHOWING) || !cursor_inside(w->hwnd, c.ptScreenPos)) return;
        ICONINFO icon{};
        if (!GetIconInfo(c.hCursor, &icon)) x5pe::fail("GetIconInfo");
        CursorBitmaps maps{icon.hbmColor, icon.hbmMask};
        BITMAP bitmap{};
        require(maps.color && GetObjectW(maps.color, sizeof(bitmap), &bitmap) &&
                bitmap.bmWidth > 0 && bitmap.bmWidth <= UINT16_MAX &&
                bitmap.bmHeight > 0 && bitmap.bmHeight <= UINT16_MAX &&
                icon.xHotspot < DWORD(bitmap.bmWidth) && icon.yHotspot < DWORD(bitmap.bmHeight),
                "unavailable ARGB cursor");
        auto b = cursor_bitmap(bitmap.bmWidth, bitmap.bmHeight);
        ClientDC source(w->hwnd);
        std::unique_ptr<unsigned long, decltype(&std::free)> pixels(
            static_cast<unsigned long *>(std::calloc(size_t(bitmap.bmWidth)*bitmap.bmHeight, 4)), std::free);
        if (!pixels) throw std::bad_alloc();
        static_assert(sizeof(unsigned long) == 4);
        require(GetDIBits(source.dc, maps.color, 0, bitmap.bmHeight, pixels.get(), &b, DIB_RGB_COLORS)
                == bitmap.bmHeight, "cursor readback failed");
        POINT pt = c.ptScreenPos;
        if (!ScreenToClient(w->hwnd, &pt)) return;
        out->x = pt.x; out->y = pt.y;
        out->width = bitmap.bmWidth; out->height = bitmap.bmHeight;
        out->xhot = icon.xHotspot; out->yhot = icon.yHotspot;
        out->pixels = pixels.get();
        out->storage = pixels.release();
    });
}
extern "C" void x5_cursor_read_free(void *storage) { std::free(storage); }
