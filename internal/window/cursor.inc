// SPDX-License-Identifier: MIT

#include "cursor.h"
#include <X11/Xcursor/Xcursor.h>
#include <X11/extensions/Xrender.h>
#include <X11/extensions/Xfixes.h>

extern "C" int x5_cursor_image(x5_window *w, int width, int height, int xhot,
                               int yhot, const uint32_t *pixels, uint64_t *out,
                               x5_win_error *f) {
  return attempt(f, [&] {
    require(XcursorSupportsARGB(w->display), "X11 display lacks ARGB cursors");
    auto *raw = XcursorImageCreate(width, height);
    require(raw != nullptr, "Xcursor frame allocation failed");
    std::unique_ptr<XcursorImage, decltype(&XcursorImageDestroy)> image(
        raw, XcursorImageDestroy);
    image->xhot = xhot;
    image->yhot = yhot;
    std::copy_n(pixels, size_t(width) * height, image->pixels);
    *out = XcursorImageLoadCursor(w->display, image.get());
    require(*out != None, "Xcursor returned no ARGB resource");
  });
}
extern "C" int x5_cursor_sequence(x5_window *w, const uint64_t *ids,
                                  const uint32_t *ms, int count,
                                  const char *type, uint64_t *out,
                                  x5_win_error *f) {
  return attempt(f, [&] {
    require(count > 0, "empty Xcursor sequence");
    Cursor cursor = ids[0];
    if (count > 1) {
      require(XcursorSupportsAnim(w->display),
              "X11 display lacks animated cursors");
      const long extended = XExtendedMaxRequestSize(w->display);
      const long limit = extended ? extended : XMaxRequestSize(w->display);


      const uint64_t words = 2 + uint64_t(count) * 2;
      require(words + (words > 0xffffu) <= uint64_t(limit),
              "cursor sequence exceeds actual X11 request length");
      std::vector<XAnimCursor> seq(count);
      for (int i = 0; i < count; ++i)
        seq[i] = {Cursor(ids[i]), ms[i]};
      cursor = XRenderCreateAnimCursor(w->display, count, seq.data());
      require(cursor != None, "XRender returned no animated cursor");
    }
    int ev, err;
    if (XFixesQueryExtension(w->display, &ev, &err))
      XFixesSetCursorName(w->display, cursor, type);
    *out = cursor;
  });
}
extern "C" int x5_cursor_define(x5_window *w, uint64_t cursor,
                                x5_win_error *f) {
  return attempt(f, [&] {
    if (!w->cursor_hidden) {
      require(XDefineCursor(w->display, w->xid, cursor) != 0,
              "X11 cursor assignment failed");
      XFlush(w->display);
    }
    w->selected_cursor = cursor;
  });
}
extern "C" int x5_cursor_hidden(x5_window *w, int hidden, x5_win_error *f) {
  return attempt(f, [&] {


    Cursor cursor = w->selected_cursor;
    if (hidden) {
      auto *blank = XcursorImageCreate(1, 1);
      require(blank != nullptr, "Xcursor blank allocation failed");
      blank->xhot = blank->yhot = 0;
      blank->pixels[0] = 0;
      cursor = XcursorImageLoadCursor(w->display, blank);
      XcursorImageDestroy(blank);
      require(cursor != None, "Xcursor returned no blank cursor");
    }
    int ok = XDefineCursor(w->display, w->xid, cursor);
    if (hidden) XFreeCursor(w->display, cursor);
    require(ok != 0, "X11 cursor visibility change failed");
    w->cursor_hidden = hidden != 0;
    XFlush(w->display);
  });
}
extern "C" int x5_cursor_free(x5_window *w, uint64_t cursor) {
  return XFreeCursor(w->display, cursor);
}

extern "C" int x5_cursor_read(x5_window *w, x5_cursor_reading *out,
                              x5_win_error *f) {
  return attempt(f, [&] {
    *out = {};
    auto *d = w->display;
    int event, error;
    require(XFixesQueryExtension(d, &event, &error), "XFixes unavailable");
    XWindowAttributes attr{};
    require(XGetWindowAttributes(d, w->xid, &attr), "cannot read game client");
    if (attr.map_state != IsViewable)
      return;
    ::Window root, child;
    int x, y, rx, ry;
    unsigned mask;
    if (!XQueryPointer(d, attr.root, &root, &child, &rx, &ry, &x, &y, &mask))
      return;


    ::Window target = child;
    while (target != None) {
      if (!XTranslateCoordinates(d, root, target, rx, ry, &x, &y, &child))
        return;
      if (target == w->xid) {
        if (child != None || x < 0 || y < 0 || x >= attr.width || y >= attr.height)
          return;
        std::unique_ptr<XFixesCursorImage, decltype(&XFree)> im(
            XFixesGetCursorImage(d), XFree);
        require(im && im->pixels, "XFixes returned no cursor image");
        if (rx != im->x || ry != im->y)
          return;
        out->x = x;
        out->y = y;
        out->width = im->width;
        out->height = im->height;
        out->xhot = im->xhot;
        out->yhot = im->yhot;
        out->pixels = im->pixels;
        out->storage = im.release();
        return;
      }
      target = child;
    }
  });
}

extern "C" void x5_cursor_read_free(void *storage) { XFree(storage); }
