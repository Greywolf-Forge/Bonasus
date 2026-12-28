// SPDX-License-Identifier: MIT


namespace {
void private_scene_rid(x5_window &w, x5_window::Value &out, uint64_t id) {


    w.make_rid(out.data, &id);
    out.live = true;
}
uint64_t private_scene_rid_id(x5_window &w, x5_window::Value &rid) {
    require(w.type(rid.data) == GDEXTENSION_VARIANT_TYPE_RID,
            "PrivateScene result is not RID");
    uint64_t id = 0;
    w.read_rid(&id, rid.data);
    return id;
}
void private_scene_viewport_rid(x5_window &w, void *viewport, x5_window::Value &rid) {
    require(viewport, "missing PrivateScene viewport");
    w.run(viewport, "get_viewport_rid", nullptr, 0, rid);
    require(private_scene_rid_id(w, rid) != 0, "PrivateScene viewport has no RID");
}
void private_scene_bool(x5_window &w, x5_window::Value &out, bool enabled) {
    x5_scene_arg a{};
    a.kind = X5_SCENE_BOOL;
    a.number = enabled;
    arg(w, out, a);
}
bool private_scene_camera_set_raw(x5_window &w, x5_window::Value &camera,
        bool enabled, const float view[12], const float projection[16],
        bool orthogonal, const int32_t pixel_viewport[4]) {
    x5_window::Value enabled_value(w), view_value(w), projection_value(w),
        orthogonal_value(w), viewport_value(w), result(w);
    private_scene_bool(w, enabled_value, enabled);
    private_scene_bool(w, orthogonal_value, orthogonal);
    auto make = w.symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>(
        "get_variant_from_type_constructor");
    auto transform = make(GDEXTENSION_VARIANT_TYPE_TRANSFORM3D);
    auto matrix = make(GDEXTENSION_VARIANT_TYPE_PROJECTION);
    auto rectangle = make(GDEXTENSION_VARIANT_TYPE_RECT2I);
    require(transform && matrix && rectangle, "PrivateScene camera value ABI unavailable");


    float native_view[12]{view[0], view[3], view[6], view[1], view[4], view[7],
        view[2], view[5], view[8], view[9], view[10], view[11]};
    transform(view_value.data, native_view);
    view_value.live = true;


    matrix(projection_value.data, const_cast<float *>(projection));
    projection_value.live = true;
    rectangle(viewport_value.data, const_cast<int32_t *>(pixel_viewport));
    viewport_value.live = true;
    const GDExtensionConstVariantPtr args[]{camera.data, enabled_value.data,
        view_value.data, projection_value.data, orthogonal_value.data, viewport_value.data};
    w.run(w.service("RenderingServer"), "camera_set_source_display_raw_camera", args, 6, result);
    require(w.type(result.data) == GDEXTENSION_VARIANT_TYPE_BOOL,
            "PrivateScene raw camera result is not BOOL");
    return w.boolean(result.data) != 0;
}
void private_scene_frame_key(x5_window &w, x5_window::Value &dictionary,
        const char *name, x5_window::Value &out) {
    const auto key = bridge_field_key(w, name);
    GDExtensionBool valid{};
    w.get_keyed(
        dictionary.data, key, out.data, &valid);
    out.live = true;
    require(valid, "PrivateScene raw frame is missing a field");
}
int64_t private_scene_frame_int(x5_window &w, x5_window::Value &dictionary, const char *name) {
    x5_window::Value value(w);
    private_scene_frame_key(w, dictionary, name, value);
    require(w.type(value.data) == GDEXTENSION_VARIANT_TYPE_INT,
            "PrivateScene raw frame field is not INT");
    int64_t result = 0;
    w.as_int(&result, value.data);
    return result;
}
bool private_scene_frame_bool(x5_window &w, x5_window::Value &dictionary, const char *name) {
    x5_window::Value value(w);
    private_scene_frame_key(w, dictionary, name, value);
    require(w.type(value.data) == GDEXTENSION_VARIANT_TYPE_BOOL,
            "PrivateScene raw frame field is not BOOL");
    return w.boolean(value.data) != 0;
}
void private_scene_frame(x5_window &w, void *viewport, const char *method,
        x5_private_scene_frame_v1 &out) {
    x5_window::Value rid(w), result(w);
    private_scene_viewport_rid(w, viewport, rid);
    const GDExtensionConstVariantPtr args[]{rid.data};
    w.run(w.service("RenderingServer"), method, args, 1, result);
    require(w.type(result.data) == GDEXTENSION_VARIANT_TYPE_DICTIONARY,
            "PrivateScene raw frame result is not Dictionary");


    out.epoch = private_scene_frame_int(w, result, "epoch");
    out.engine_frame = private_scene_frame_int(w, result, "engine_frame");
    out.status = private_scene_frame_int(w, result, "status");
    out.reason = private_scene_frame_int(w, result, "reason");
    out.raw_scene_clear_submitted = private_scene_frame_bool(w, result, "raw_scene_clear_submitted");
    out.scene_path_completed = private_scene_frame_bool(w, result, "scene_path_completed");
}
}

extern "C" int x5_private_scene_camera_create_v1(x5_window *w, void *viewport,
        uint64_t *camera_rid, x5_win_error *error) {
    if (camera_rid) *camera_rid = 0;
    return attempt(error, [&] {
        require(w && viewport && camera_rid, "missing PrivateScene camera creation arguments");
        x5_window::Value camera(*w), viewport_rid(*w), result(*w);
        auto server = w->service("RenderingServer");
        auto read = w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_RID);
        require(read, "PrivateScene camera RID reader unavailable");
        private_scene_viewport_rid(*w, viewport, viewport_rid);
        w->run(server, "camera_create", nullptr, 0, camera);
        require(w->type(camera.data) == GDEXTENSION_VARIANT_TYPE_RID,
                "RenderingServer camera_create result is not RID");
        read(camera_rid, camera.data);
        require(*camera_rid != 0, "RenderingServer returned an empty camera RID");


        const GDExtensionConstVariantPtr args[]{viewport_rid.data, camera.data};
        w->run(server, "viewport_attach_camera", args, 2, result);
    });
}
extern "C" int x5_private_scene_camera_set_v1(x5_window *w, uint64_t camera_rid,
        int enabled, const float view[12], const float projection[16], int orthogonal,
        const int32_t pixel_viewport[4], int *accepted, x5_win_error *error) {
    if (accepted) *accepted = 0;
    return attempt(error, [&] {
        require(w && camera_rid && view && projection && pixel_viewport && accepted,
                "missing PrivateScene raw camera arguments");
        x5_window::Value camera(*w);
        private_scene_rid(*w, camera, camera_rid);
        *accepted = private_scene_camera_set_raw(*w, camera, enabled != 0,
            view, projection, orthogonal != 0, pixel_viewport);
    });
}
extern "C" int x5_private_scene_camera_free_v1(x5_window *w, void *viewport,
        uint64_t camera_rid, int *released, x5_win_error *error) {
    if (released) *released = 0;
    return attempt(error, [&] {
        require(w && viewport && camera_rid && released, "missing PrivateScene camera release arguments");
        x5_window::Value camera(*w), viewport_rid(*w), empty(*w), detached(*w), freed(*w);
        private_scene_rid(*w, camera, camera_rid);
        const float view[12]{1,0,0,0,1,0,0,0,1,0,0,0};
        const float projection[16]{1,0,0,0,0,1,0,0,0,0,1,0,0,0,0,1};
        const int32_t rectangle[4]{};
        require(private_scene_camera_set_raw(*w, camera, false, view, projection, false, rectangle),
                "provider refused PrivateScene raw camera disable");
        private_scene_viewport_rid(*w, viewport, viewport_rid);
        private_scene_rid(*w, empty, 0);
        const GDExtensionConstVariantPtr detach_args[]{viewport_rid.data, empty.data};
        auto server = w->service("RenderingServer");
        w->run(server, "viewport_attach_camera", detach_args, 2, detached);
        const GDExtensionConstVariantPtr free_args[]{camera.data};
        w->run(server, "free_rid", free_args, 1, freed);
        *released = 1;

    });
}
extern "C" int x5_private_scene_raw_clear_v1(x5_window *w, void *viewport,
        int enabled, const float rgba[4], x5_win_error *error) {
    return attempt(error, [&] {
        require(w && viewport && rgba, "missing PrivateScene raw clear arguments");
        x5_window::Value rid(*w), enabled_value(*w), color(*w), result(*w);
        private_scene_viewport_rid(*w, viewport, rid);
        private_scene_bool(*w, enabled_value, enabled != 0);
        w->color(color.data, const_cast<float *>(rgba));
        color.live = true;
        const GDExtensionConstVariantPtr args[]{rid.data, enabled_value.data, color.data};
        w->run(w->service("RenderingServer"), "viewport_set_source_display_raw_clear", args, 3, result);
    });
}
extern "C" int x5_private_scene_raw_clear_state_v1(x5_window *w, void *viewport,
        int *enabled, float rgba[4], x5_win_error *error) {
    if (enabled) *enabled = 0;
    if (rgba) std::fill_n(rgba, 4, 0.0f);
    return attempt(error, [&] {
        require(w && viewport && enabled && rgba, "missing PrivateScene raw clear readback arguments");
        x5_window::Value rid(*w), enabled_value(*w), color(*w);
        private_scene_viewport_rid(*w, viewport, rid);
        const GDExtensionConstVariantPtr args[]{rid.data};
        auto server = w->service("RenderingServer");
        w->run(server, "viewport_is_source_display_raw_clear_enabled", args, 1, enabled_value);
        require(w->type(enabled_value.data) == GDEXTENSION_VARIANT_TYPE_BOOL,
                "PrivateScene raw clear enabled is not BOOL");
        *enabled = w->boolean(enabled_value.data) != 0;
        w->run(server, "viewport_get_source_display_raw_clear_color", args, 1, color);
        require(w->type(color.data) == GDEXTENSION_VARIANT_TYPE_COLOR,
                "PrivateScene raw clear value is not Color");
        auto read = w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_COLOR);
        require(read, "PrivateScene Color reader unavailable");
        read(rgba, color.data);
    });
}
extern "C" int x5_private_scene_observe_v1(x5_window *w, void *viewport,
        x5_private_scene_frame_v1 *out, x5_win_error *error) {
    if (out) *out = {};
    return attempt(error, [&] {
        require(w && viewport && out, "missing PrivateScene frame observation arguments");
        private_scene_frame(*w, viewport, "viewport_get_source_display_raw_frame", *out);
    });
}
extern "C" int x5_private_scene_draw_v1(x5_window *w, void *viewport,
        x5_private_scene_frame_v1 *out, x5_win_error *error) {
    if (out) *out = {};
    return attempt(error, [&] {
        require(w && viewport && out, "missing PrivateScene target DRAW arguments");
        private_scene_frame(*w, viewport, "viewport_draw_source_display_target", *out);
    });
}
extern "C" int x5_private_scene_disable_2d_v1(x5_window *w, void *viewport,
        int disabled, x5_win_error *error) {
    return attempt(error, [&] {
        require(w && viewport, "missing PrivateScene disable2D arguments");
        x5_window::Value rid(*w), value(*w), result(*w);
        private_scene_viewport_rid(*w, viewport, rid);
        private_scene_bool(*w, value, disabled != 0);
        const GDExtensionConstVariantPtr args[]{rid.data, value.data};
        w->run(w->service("RenderingServer"), "viewport_set_disable_2d", args, 2, result);
    });
}
extern "C" int x5_private_scene_size_v1(x5_window *w, void *viewport,
        int32_t width, int32_t height, x5_win_error *error) {
    return attempt(error, [&] {
        require(w && viewport, "missing PrivateScene size arguments");
        x5_window::Value size(*w), result(*w), observed(*w);
        int32_t extent[2]{width, height};
        auto make = w->symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>(
            "get_variant_from_type_constructor")(GDEXTENSION_VARIANT_TYPE_VECTOR2I);
        auto read = w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_VECTOR2I);
        require(make && read, "PrivateScene Vector2i ABI unavailable");
        make(size.data, extent);
        size.live = true;
        const GDExtensionConstVariantPtr args[]{size.data};
        w->run(viewport, "set_size", args, 1, result);
        w->run(viewport, "get_size", nullptr, 0, observed);
        require(w->type(observed.data) == GDEXTENSION_VARIANT_TYPE_VECTOR2I,
                "PrivateScene size readback is not Vector2i");
        int32_t actual[2]{};
        read(actual, observed.data);
        require(actual[0] == width && actual[1] == height,
                "PrivateScene actual viewport size differs from requested int32 extent");
    });
}
