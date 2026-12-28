#include "source_renderer_onscreen_native.h"



struct x5_source_onscreen_lease {
    x5_window *window;
    x5_window::Value texture;
    explicit x5_source_onscreen_lease(x5_window &w) : window(&w), texture(w) {}
};

namespace {
int64_t onscreen_integer(x5_window &w, void *object, const char *method) {
    x5_window::Value value(w);
    w.run(object, method, nullptr, 0, value);
    require(w.type(value.data) == GDEXTENSION_VARIANT_TYPE_INT, method);
    int64_t result = 0;
    w.as_int(&result, value.data);
    return result;
}
uint64_t onscreen_rid(x5_window &w, void *object, const char *method) {
    x5_window::Value value(w);
    w.run(object, method, nullptr, 0, value);
    const uint64_t result = private_scene_rid_id(w, value);
    require(result != 0, "onscreen resource has a NULL RID");
    return result;
}
x5_source_onscreen_color_v1 onscreen_color_state(x5_window &w, x5_source_onscreen_lease &lease) {
    require(lease.window == &w, "onscreen texture belongs to another Window");
    x5_window::Value root(w), current(w);
    void *target = presentation_root(w, root);
    require(onscreen_integer(w, target, "get_window_id") == 0,
            "onscreen bridge admits only the actual root Window");
    w.run(target, "get_texture", nullptr, 0, current);
    void *image = as_object(w, current);
    require(image == as_object(w, lease.texture), "root onscreen Texture2D was replaced");
    x5_source_onscreen_color_v1 state{};
    state.root_object = static_cast<uint64_t>(onscreen_integer(w, target, "get_instance_id"));
    state.viewport = onscreen_rid(w, target, "get_viewport_rid");
    state.texture_object = static_cast<uint64_t>(onscreen_integer(w, image, "get_instance_id"));
    state.texture = onscreen_rid(w, image, "get_rid");
    state.width = onscreen_integer(w, image, "get_width");
    state.height = onscreen_integer(w, image, "get_height");
    const auto renderer = renderer_identity(w);
    require(renderer.backend == w.rendering_backend, "onscreen renderer incarnation changed");
    state.backend = renderer.backend;
    require(state.root_object && state.texture_object && state.width > 0 && state.height > 0 &&
            state.width <= UINT32_MAX && state.height <= UINT32_MAX,
            "onscreen texture has no physical DWORD extent");
    return state;
}
}

extern "C" int x5_source_onscreen_color_v1_acquire(x5_window *w, x5_source_onscreen_lease **out,
                                                x5_source_onscreen_color_v1 *state, x5_win_error *error) {
    if (out) *out = nullptr;
    return attempt(error, [&] {
        require(w && out && state, "missing onscreen acquisition receiver");
        auto lease = std::make_unique<x5_source_onscreen_lease>(*w);
        x5_window::Value root(*w);
        void *target = presentation_root(*w, root);
        w->run(target, "get_texture", nullptr, 0, lease->texture);
        *state = onscreen_color_state(*w, *lease);
        *out = lease.release();
    });
}
extern "C" int x5_source_onscreen_color_v1_observe(x5_window *w, x5_source_onscreen_lease *lease,
                                                x5_source_onscreen_color_v1 *state, x5_win_error *error) {
    return attempt(error, [&] {
        require(w && lease && state, "missing onscreen observation receiver");
        *state = onscreen_color_state(*w, *lease);
    });
}
extern "C" int x5_source_onscreen_color_v1_release(x5_window *w, x5_source_onscreen_lease *lease,
                                                x5_win_error *error) {
    return attempt(error, [&] {
        require(w && lease && lease->window == w, "missing same-Window onscreen lease");
        delete lease;
    });
}
