// SPDX-License-Identifier: MIT

#include <climits>

namespace {
uint32_t rendering_device_limit(x5_window &w, void *device, const char *constant) {
    require(device && constant, "missing actual RenderingDevice limit operand");
    x5_window::Value cls(w), name(w), present(w), key(w), result(w);
    auto text = [&](x5_window::Value &value, const char *literal) {
        x5_scene_arg input{};
        input.kind = X5_SCENE_TEXT;
        input.text = literal;
        input.length = std::strlen(literal);
        arg(w, value, input);
    };
    text(cls, "RenderingDevice");
    text(name, constant);
    const GDExtensionConstVariantPtr names[]{cls.data, name.data};
    w.run(w.service("ClassDB"), "class_has_integer_constant", names, 2, present);
    require(w.type(present.data) == GDEXTENSION_VARIANT_TYPE_BOOL && w.boolean(present.data),
            "RenderingDevice limit constant unavailable");
    w.run(w.service("ClassDB"), "class_get_integer_constant", names, 2, key);
    require(w.type(key.data) == GDEXTENSION_VARIANT_TYPE_INT,
            "RenderingDevice limit key is not integer");
    const GDExtensionConstVariantPtr args[]{key.data};
    w.run(device, "limit_get", args, 1, result);
    const auto value = int_result(w, result);
    require(value > 0 && static_cast<uint64_t>(value) <= UINT32_MAX,
            "RenderingDevice limit unavailable or outside ABI");
    return static_cast<uint32_t>(value);
}

int rendering_texture_extent_2d(x5_window &w) {
    require(w.instance && (w.rendering_backend == X5_RENDERER_COMPATIBILITY ||
                          w.rendering_backend == X5_RENDERER_FORWARD_PLUS),
            "texture extent has no active Window renderer");
    x5_window::Value thread(w);
    w.run(w.service("RenderingServer"), "is_on_render_thread", nullptr, 0, thread);
    require(w.type(thread.data) == GDEXTENSION_VARIANT_TYPE_BOOL && w.boolean(thread.data),
            "texture extent query requires the renderer owner thread");
    if (w.rendering_backend == X5_RENDERER_FORWARD_PLUS) {
        x5_window::Value device(w);
        w.run(w.service("RenderingServer"), "get_rendering_device", nullptr, 0, device);
        auto *actual = as_object(w, device);
        const auto limit = rendering_device_limit(w, actual, "LIMIT_MAX_TEXTURE_SIZE_2D");
        require(limit <= INT_MAX, "RenderingDevice texture extent exceeds the font ABI");
        return static_cast<int>(limit);
    }


    require(w.owns_gl(w.handle(3)),
            "texture extent query requires the current Window GLX context");
    GLint limit = 0;
    glGetIntegerv(GL_MAX_TEXTURE_SIZE, &limit);
    require(limit > 0, "OpenGL texture extent is unavailable");
    return limit;
}
}
