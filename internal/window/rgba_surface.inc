struct x5_rgba_surface {
    x5_texture texture;
    x5_window::Value image;
    uint32_t width, height;
    x5_rgba_surface(x5_window &w, uint32_t x, uint32_t y)
        : texture(w), image(w), width(x), height(y) {}
};

namespace {
void upload_rgba(x5_window &w, x5_rgba_surface &v, const uint8_t *data, size_t count, bool first) {
    require(v.width && v.height && v.width <= INT32_MAX && v.height <= INT32_MAX &&
            uint64_t(v.width) * v.height * 4 == count, "invalid RGBA surface dimensions");
    constexpr int32_t rgba8 = 5;
    set_image_data(w, v.image, data, count, v.width, v.height, rgba8, false);
    x5_window::Value ignored(w);
    const GDExtensionConstVariantPtr args[]{v.image.data};
    w.run(as_object(w, v.texture.object), first ? "set_image" : "update", args, 1, ignored);
}
}

extern "C" x5_rgba_surface *x5_rgba_begin(x5_window *w, uint32_t width, uint32_t height,
                                              const uint8_t *data, size_t count, x5_win_error *err) {
    std::unique_ptr<x5_rgba_surface> surface;
    bool ok = attempt(err, [&] {
        surface = std::make_unique<x5_rgba_surface>(*w, width, height);
        instantiate_resource(*w, "Image", surface->image);
        instantiate_resource(*w, "ImageTexture", surface->texture.object);
        upload_rgba(*w, *surface, data, count, true);
    });
    return ok ? surface.release() : nullptr;
}
extern "C" int x5_rgba_update(x5_window *w, x5_rgba_surface *v,
                                const uint8_t *data, size_t n, x5_win_error *err) {
    return attempt(err, [&] { upload_rgba(*w, *v, data, n, false); });
}
extern "C" int x5_rgba_bind(x5_window *w, void *node, x5_rgba_surface *v, x5_win_error *err) {
    return x5_texture_bind(w, node, &v->texture, err);
}
extern "C" void x5_rgba_end(x5_rgba_surface *v) { delete v; }
