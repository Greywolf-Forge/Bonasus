// SPDX-License-Identifier: MIT
#pragma once
#include <GL/gl.h>
#include <GL/glx.h>
#include <GL/glext.h>
#include <X11/Xatom.h>
#include <X11/Xlib.h>
#include <X11/Xutil.h>
#include <X11/extensions/Xrandr.h>
#include <dlfcn.h>
#include <fcntl.h>
#include <unistd.h>
namespace {
constexpr auto display_driver = "x11";
struct Directory {
    int fd = open(".", O_RDONLY | O_DIRECTORY | O_CLOEXEC);
    Directory() { require(fd >= 0, "cannot retain working directory"); }
    ~Directory() {
        if (fchdir(fd) != 0)
            std::abort();
        close(fd);
    }
};

void preflight_surface(bool compatibility) {
    for (const char *name : {"libX11.so.6", "libXcursor.so.1", "libXext.so.6",
                             "libXrender.so.1", "libXi.so.6",
                             compatibility ? "libGL.so.1" : "libvulkan.so.1"}) {
        auto *lib = dlopen(name, RTLD_NOW | RTLD_LOCAL);
        if (!lib)
            throw std::runtime_error(std::string("unavailable graphics dependency: ") +
                                     name);
        dlclose(lib);
    }
    require(XInitThreads() != 0, "cannot initialize Xlib threads");
    Display *preflight = XOpenDisplay(nullptr);
    require(preflight != nullptr, "cannot connect to selected X display");
    int opcode, event, error;
    bool context_extension = !compatibility ||
        XQueryExtension(preflight, "GLX", &opcode, &event, &error);
    XCloseDisplay(preflight);
    require(context_extension, "selected X server has no GLX for Compatibility");
}
void *open_provider(x5_library_file fd) {
    auto path = "/proc/" + std::to_string(getpid()) + "/fd/" + std::to_string(fd);
    auto *library = dlopen(path.c_str(), RTLD_NOW | RTLD_LOCAL);
    if (!library)
        throw std::runtime_error(dlerror());
    return library;
}
void close_library(void *library) { dlclose(library); }
void *library_symbol(void *library, const char *name) { return dlsym(library, name); }
void *open_vulkan() { return dlopen("libvulkan.so.1", RTLD_NOW | RTLD_LOCAL); }
auto gl_symbol(const char *name) { return glXGetProcAddress(reinterpret_cast<const GLubyte *>(name)); }
}
struct NativeSurface {
    Display *display = nullptr;
    Window xid = 0;
    Cursor selected_cursor = None;
    bool cursor_hidden = false;
    template<class Owner> void attach(Owner &w) {
        display = reinterpret_cast<Display *>(w.handle(0));
        xid = static_cast<Window>(w.handle(1));
    }
    void detach() {}
    bool attached() const { return display && xid; }
    bool owns_gl(uint64_t context) const {
        return glXGetCurrentDisplay() == display &&
               glXGetCurrentContext() == reinterpret_cast<GLXContext>(context) &&
               glXGetCurrentDrawable() == xid;
    }
    struct Extent { int width, height; bool mapped; };
    Extent extent() const {
        XWindowAttributes a{};
        require(XGetWindowAttributes(display,xid,&a), "cannot observe native window");
        return {a.width, a.height, a.map_state == IsViewable};
    }
    void frame(int32_t *frame_extents, int32_t *client_pos) const {
        Atom extents_atom = XInternAtom(display, "_NET_FRAME_EXTENTS", True);
        if (extents_atom != None) {
            Atom type = None;
            int format = 0;
            unsigned long count = 0, remaining = 0;
            unsigned char *data = nullptr;
            if (XGetWindowProperty(display, xid, extents_atom, 0, 4, False, XA_CARDINAL,
                                   &type, &format, &count, &remaining, &data) == Success &&
                data) {
                std::unique_ptr<unsigned char, decltype(&XFree)> owned(data, XFree);
                if (format == 32 && count >= 4) {
                    const auto *vals = reinterpret_cast<const long *>(data);
                    for (int i = 0; i < 4; ++i) {
                        frame_extents[i] = vals[i] > 0 ? static_cast<int32_t>(vals[i]) : 0;
                    }
                }
            }
        }
        XWindowAttributes attrs{};
        require(XGetWindowAttributes(display, xid, &attrs), "cannot observe native window");
        int cx = 0, cy = 0;
        ::Window child = None;
        require(XTranslateCoordinates(display, xid, attrs.root, 0, 0, &cx, &cy, &child),
                "cannot translate window origin");
        client_pos[0] = cx;
        client_pos[1] = cy;
    }
};
