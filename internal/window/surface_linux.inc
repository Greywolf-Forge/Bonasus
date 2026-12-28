extern "C" int x5_window_inventory_v1(x5_window *w, x5_inventory *out, x5_win_error *e) {
    *out = {};
    auto ok = attempt(e, [&] {
        std::unique_ptr<Display, decltype(&XCloseDisplay)> early(nullptr, XCloseDisplay);
        if (!w) {
            require(XInitThreads() != 0, "cannot initialize Xlib threads");
            early.reset(XOpenDisplay(nullptr));
            require(early != nullptr, "cannot connect to selected X display");
        }
        auto *d = w ? w->display : early.get();
        const Window selected = w ? w->xid : DefaultRootWindow(d);
        XWindowAttributes a{};
        require(XGetWindowAttributes(d, selected, &a) && a.map_state == IsViewable,
                "selected native window is not mapped");
        require(a.visual && a.visual->c_class == TrueColor && a.depth == 24 &&
                    ImageByteOrder(d) == LSBFirst && a.visual->red_mask == 0x00ff0000 &&
                    a.visual->green_mask == 0x0000ff00 && a.visual->blue_mask == 0x000000ff,
                "current visual is outside the qualified RGB888 display format");
        int npix{};
        std::unique_ptr<XPixmapFormatValues, decltype(&XFree)> pix(XListPixmapFormats(d, &npix),
                                                                   XFree);
        require(pix && npix > 0, "no native X pixmap formats");
        int matches = 0;
        for (int i = 0; i < npix; i++)
            if (pix.get()[i].depth == a.depth) {
                require(pix.get()[i].bits_per_pixel == 32,
                        "current RGB888 visual lacks 32-bit storage");
                matches++;
            }
        require(matches == 1, "ambiguous RGB888 native storage");
        int x, y;
        Window child;
        require(XTranslateCoordinates(d, selected, a.root, 0, 0, &x, &y, &child),
                "cannot locate own window");
        out->client = {x, y, a.width, a.height};
        int major, minor;
        require(XRRQueryVersion(d, &major, &minor) && (major > 1 || (major == 1 && minor >= 3)),
                "requires RandR 1.3");
        using Resources = std::unique_ptr<XRRScreenResources, decltype(&XRRFreeScreenResources)>;
        Resources res(XRRGetScreenResourcesCurrent(d, a.root), XRRFreeScreenResources);
        require(res && res->noutput > 0, "empty RandR inventory");
        out->outputs = static_cast<x5_output *>(std::calloc(res->noutput, sizeof(x5_output)));
        if (!out->outputs)
            throw std::bad_alloc();
        const RROutput primary = XRRGetOutputPrimary(d, a.root);
        bool found_primary = false;
        for (int i = 0; i < res->noutput; i++) {
            auto id = res->outputs[i];
            std::unique_ptr<XRROutputInfo, decltype(&XRRFreeOutputInfo)> o(
                XRRGetOutputInfo(d, res.get(), id), XRRFreeOutputInfo);
            require(o != nullptr, "RandR output query failed");
            require(o->connection != RR_UnknownConnection, "unknown RandR connection state");
            if (o->connection != RR_Connected || o->crtc == None)
                continue;
            std::unique_ptr<XRRCrtcInfo, decltype(&XRRFreeCrtcInfo)> c(
                XRRGetCrtcInfo(d, res.get(), o->crtc), XRRFreeCrtcInfo);
            require(c && c->mode != None && c->width && c->height && o->nmode > 0 && o->nameLen > 0,
                    "invalid RandR output");
            auto &dst = out->outputs[out->count++];
            dst.name = strndup(o->name, o->nameLen);
            dst.box = {c->x, c->y, int(c->width), int(c->height)};
            dst.work_area = dst.box;
            {
                auto read_cardinals = [&](const char *atom_name) -> std::vector<long> {
                    Atom atom = XInternAtom(d, atom_name, True);
                    if (atom == None)
                        return {};
                    Atom type = None;
                    int format = 0;
                    unsigned long count = 0, remaining = 0;
                    unsigned char *data = nullptr;
                    if (XGetWindowProperty(d, a.root, atom, 0, 1024, False, XA_CARDINAL, &type,
                                           &format, &count, &remaining, &data) != Success ||
                        !data)
                        return {};
                    std::unique_ptr<unsigned char, decltype(&XFree)> owned(data, XFree);
                    if (format != 32 || count == 0)
                        return {};
                    const auto *vals = reinterpret_cast<const long *>(data);
                    return std::vector<long>(vals, vals + count);
                };
                auto intersect = [](x5_box outer, x5_box inner) -> x5_box {
                    int x1 = std::max(outer.x, inner.x);
                    int y1 = std::max(outer.y, inner.y);
                    int x2 = std::min(outer.x + outer.w, inner.x + inner.w);
                    int y2 = std::min(outer.y + outer.h, inner.y + inner.h);
                    if (x2 <= x1 || y2 <= y1)
                        return outer;
                    return {x1, y1, x2 - x1, y2 - y1};
                };
                unsigned long desktop = 0;
                if (auto cur = read_cardinals("_NET_CURRENT_DESKTOP"); !cur.empty() && cur[0] >= 0)
                    desktop = static_cast<unsigned long>(cur[0]);
                bool matched_gtk = false;
                std::string gtk_name = "_GTK_WORKAREAS_D" + std::to_string(desktop);
                if (auto gtk = read_cardinals(gtk_name.c_str());
                    gtk.size() >= 4 && gtk.size() % 4 == 0) {
                    for (size_t k = 0; k + 3 < gtk.size(); k += 4) {
                        x5_box wa{int(gtk[k]), int(gtk[k + 1]), int(gtk[k + 2]), int(gtk[k + 3])};
                        if (wa.w > 0 && wa.h > 0 &&
                            wa.x < dst.box.x + dst.box.w && wa.x + wa.w > dst.box.x &&
                            wa.y < dst.box.y + dst.box.h && wa.y + wa.h > dst.box.y) {
                            dst.work_area = intersect(dst.box, wa);
                            matched_gtk = true;
                            break;
                        }
                    }
                }
                if (!matched_gtk) {
                    if (auto net = read_cardinals("_NET_WORKAREA");
                        net.size() >= (desktop + 1) * 4) {
                        size_t base = desktop * 4;
                        x5_box wa{int(net[base]), int(net[base + 1]),
                                  int(net[base + 2]), int(net[base + 3])};
                        if (wa.w > 0 && wa.h > 0)
                            dst.work_area = intersect(dst.box, wa);
                    }
                }
            }
            dst.cloned = c->noutput != 1;
            dst.primary = id == primary;
            found_primary |= dst.primary != 0;
            dst.modes = static_cast<x5_mode *>(std::calloc(o->nmode, sizeof(x5_mode)));
            if (!dst.name || !dst.modes)
                throw std::bad_alloc();
            bool current = false;
            for (int j = 0; j < o->nmode; j++) {
                auto *m = std::find_if(res->modes, res->modes + res->nmode,
                                       [&](const auto &m) { return m.id == o->modes[j]; });
                require(m != res->modes + res->nmode && m->width && m->height,
                        "invalid RandR mode");
                dst.modes[dst.count++] = {int(m->width), int(m->height)};
                current |= m->id == c->mode;
            }
            require(current, "current mode absent from active output");
        }
        require(primary == None || found_primary, "RandR primary is not active");
        require(XRRGetOutputPrimary(d, a.root) == primary, "display primary changed during capture");
        Resources after(XRRGetScreenResourcesCurrent(d, a.root), XRRFreeScreenResources);
        require(after && after->timestamp == res->timestamp &&
                    after->configTimestamp == res->configTimestamp,
                "display topology changed during capture");
    });
    if (!ok)
        x5_window_inventory_free_v1(out);
    return ok;
}
extern "C" int x5_window_pixel_v1(x5_window *w, uint32_t *rgb, x5_win_error *e) {
    return attempt(e, [&] {
        XWindowAttributes a{};
        require(XGetWindowAttributes(w->display, w->xid, &a) && a.map_state == IsViewable &&
                    a.visual && a.visual->c_class == TrueColor,
                "unavailable X11 TrueColor client");
        XImage *img =
            XGetImage(w->display, w->xid, a.width / 2, a.height / 2, 1, 1, AllPlanes, ZPixmap);
        require(img != nullptr, "cannot capture client pixel");
        auto value = XGetPixel(img, 0, 0);
        auto channel = [&](unsigned long mask) {
            if (!mask)
                return 0ul;
            auto shift = __builtin_ctzl(mask);
            auto hi = mask >> shift;
            return (((value & mask) >> shift) * 255 + hi / 2) / hi;
        };
        *rgb = (channel(img->red_mask) << 16) | (channel(img->green_mask) << 8) |
               channel(img->blue_mask);
        XDestroyImage(img);
    });
}

extern "C" int x5_window_capture(x5_window *w, unsigned char **rgba, int *width, int *height,
                                 x5_win_error *e) {
    return attempt(e, [&] {
        XWindowAttributes a{};
        require(XGetWindowAttributes(w->display, w->xid, &a) && a.map_state == IsViewable &&
                    a.width > 0 && a.height > 0,
                "window is not visible");
        auto *img = XGetImage(w->display, w->xid, 0, 0, a.width, a.height, AllPlanes, ZPixmap);
        require(img != nullptr, "XGetImage failed on the mapped client");
        auto free_image = [](XImage *i) { XDestroyImage(i); };
        std::unique_ptr<XImage, decltype(free_image)> image(img, free_image);
        require(img->red_mask == 0xff0000 && img->green_mask == 0xff00 && img->blue_mask == 0xff,
                "unsupported native RGB masks");
        auto size = static_cast<size_t>(a.width) * a.height * 4;
        std::unique_ptr<unsigned char, decltype(&std::free)> data(
            static_cast<unsigned char *>(std::malloc(size)), std::free);
        if (!data)
            throw std::bad_alloc();
        size_t i = 0;
        for (int y = 0; y < a.height; ++y)
            for (int x = 0; x < a.width; ++x) {
                auto v = XGetPixel(img, x, y);
                data.get()[i++] = v >> 16;
                data.get()[i++] = v >> 8;
                data.get()[i++] = v;
                data.get()[i++] = 255;
            }
        *width = a.width;
        *height = a.height;
        *rgba = data.release();
    });
}
