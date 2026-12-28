// SPDX-License-Identifier: MIT


namespace {
constexpr const char *private_image_group_meta = "x5_source_image_group_v1";
void private_image_window(x5_window &w, x5_window::Value &rid) {
    x5_window::Value loop(w), scene(w), viewport(w);
    w.run(w.service("Engine"), "get_main_loop", nullptr, 0, loop);
    w.run(as_object(w, loop), "get_current_scene", nullptr, 0, scene);
    w.run(as_object(w, scene), "get_viewport", nullptr, 0, viewport);
    private_scene_viewport_rid(w, as_object(w, viewport), rid);
}
void private_image_group_state(x5_window &w, uint64_t id, x5_window::Value &state) {
    require(id, "missing actual image group RID");
    x5_window::Value group(w); private_scene_rid(w, group, id);
    const GDExtensionConstVariantPtr args[]{group.data};
    w.run(w.service("RenderingServer"), "source_display_group_get_state", args, 1, state);
    require(w.type(state.data) == GDEXTENSION_VARIANT_TYPE_DICTIONARY, "image group state is not Dictionary");
}
uint64_t private_image_group_field(x5_window &w, x5_window::Value &state, const char *key) {
    x5_window::Value value(w); private_scene_frame_key(w, state, key, value);
    return private_scene_rid_id(w, value);
}
void private_image_frame_value(x5_window &w, x5_window::Value &state, x5_private_scene_frame_v1 &out) {
    out.epoch = private_scene_frame_int(w, state, "epoch");
    out.engine_frame = private_scene_frame_int(w, state, "engine_frame");
    out.status = private_scene_frame_int(w, state, "status");
    out.reason = private_scene_frame_int(w, state, "reason");
    out.raw_scene_clear_submitted = private_scene_frame_bool(w, state, "raw_scene_clear_submitted");
    out.scene_path_completed = private_scene_frame_bool(w, state, "scene_path_completed");
}
uint64_t private_image_target_group(x5_window &w, void *target) {
    x5_window::Value group(w);
    if (!target || !source_display_read_meta(w, target, private_image_group_meta, group)) return 0;
    const uint64_t id = private_scene_rid_id(w, group);
    require(id, "image target lost its group RID");
    return id;
}


void *private_image_group_profile(x5_window &w, void *target, uint64_t id, int *out) {

    auto &observation = w.water_observation;
    x5_window::Value state(w), window(w), viewport(w), actual(w);
    if (observation.active && observation.group == id) {
        w.run(target, "get_viewport", nullptr, 0, viewport);
        void *port = as_object(w, viewport);
        private_scene_viewport_rid(w, port, actual);
        require(private_scene_rid_id(w, actual) == observation.viewport,
                "image target changed its Window during water submission");
        require(source_display_profile(w, target) == observation.profile &&
                source_display_meta(w, target, source_display_target_meta, "water image target") ==
                    (observation.profile != X5_SOURCE_DISPLAY_PROFILE_DEFAULT),
                "image target changed its physical output profile");
        if (out) *out = observation.profile;
        return port;
    }
    private_image_group_state(w, id, state);
    private_image_window(w, window);
    require(private_scene_frame_bool(w, state, "ready"), "image group is not ready");
    require(private_image_group_field(w, state, "window_viewport") == private_scene_rid_id(w, window),
            "image group belongs to another Window");
    w.run(target, "get_viewport", nullptr, 0, viewport);
    void *port = as_object(w, viewport);
    private_scene_viewport_rid(w, port, actual);
    require(private_scene_rid_id(w, actual) == private_scene_rid_id(w, window),
            "image target lost its actual Window context");
    const bool unorm = private_scene_frame_bool(w, state, "unorm8");
    const int profile = unorm ? X5_SOURCE_DISPLAY_PROFILE_MIX_TYPED_ADD : X5_SOURCE_DISPLAY_PROFILE_DEFAULT;
    require(source_display_profile(w, target) == profile &&
            source_display_meta(w, target, source_display_target_meta, "image group target") == unorm,
            "image target changed its physical output profile");
    require(unorm ? w.rendering_backend == X5_RENDERER_FORWARD_PLUS :
            w.rendering_backend == X5_RENDERER_COMPATIBILITY, "image group backend/profile mismatch");
    if (observation.active && !observation.group)
        observation = {true, id, private_scene_rid_id(w, window), profile, target, port};
    if (out) *out = profile;
    return port;
}
bool source_display_group_profile(x5_window &w, void *target, int *out) {
    const uint64_t id = private_image_target_group(w, target);
    if (!id) return false;
    private_image_group_profile(w, target, id, out);
    return true;
}
bool source_display_group_instance(x5_window &w, void *instance, void *target, bool pending, int *profile) {
    const uint64_t id = private_image_target_group(w, target);
    if (!id) return false;



    const auto &role = w.water_observation;
    void *port;
    if (role.active && role.group == id && role.target == target) {
        port = role.port;
        if (profile) *profile = role.profile;
    } else {
        port = private_image_group_profile(w, target, id, profile);
    }
    x5_window::Value viewport(w);
    w.run(instance, "get_viewport", nullptr, 0, viewport);
    if (pending && !source_display_nullable_object(w, viewport)) {
        require(!source_display_get_bool(w, instance, "is_inside_tree"), "pending image instance is already live");
        return true;
    }
    require(port == as_object(w, viewport),
            "image instance changed its actual Window");
    x5_window::Value object(w), ancestor(w);
    auto make = w.object;
    require(make, "image instance Object ABI unavailable");
    make(object.data, &instance); object.live = true;
    const GDExtensionConstVariantPtr ancestor_args[]{object.data};
    w.run(target, "is_ancestor_of", ancestor_args, 1, ancestor);
    require(source_display_boolean(w, ancestor), "image instance is outside its actual target node");
    if (!pending) {
        x5_window::Value group(w), native(w), result(w);
        private_scene_rid(w, group, id);
        w.run(instance, "get_instance", nullptr, 0, native);
        const GDExtensionConstVariantPtr args[]{group.data, native.data};
        w.run(w.service("RenderingServer"), "source_display_group_has_instance", args, 2, result);
        require(source_display_boolean(w, result), "image instance lost its actual group scenario");
    }
    return true;
}
}


extern "C" int x5_private_image_npot_limit_v1(x5_window *w, uint32_t *limit, x5_win_error *error) {
    if (limit) *limit = 0;
    return attempt(error, [&] {
        require(w && limit, "missing private NPOT texture arguments");
        const auto size = rendering_texture_extent_2d(*w);
        if (w->rendering_backend == X5_RENDERER_COMPATIBILITY) {
            GLint major{};
            glGetIntegerv(GL_MAJOR_VERSION, &major);
            require(major >= 3, "private NPOT texture requires qualified OpenGL 3 support");
        }
        *limit = static_cast<uint32_t>(size);
    });
}

extern "C" int x5_private_image_format_v1(x5_window *w, int32_t *format, x5_win_error *error) {
    if (format) *format = -1;
    return attempt(error, [&] {
        require(w && format, "missing image format arguments");
        x5_window::Value actual(*w);
        w->run(w->service("RenderingServer"), "texture_2d_get_source_display_format", nullptr, 0, actual);
        const int64_t value = int_result(*w, actual);
        require(value >= 0 && value <= INT32_MAX, "provider image format is invalid");
        *format = static_cast<int32_t>(value);
    });
}
extern "C" int x5_private_image_group_create_v1(x5_window *w, x5_texture *image,
        uint64_t *out, x5_win_error *error) {
    if (out) *out = 0;
    return attempt(error, [&] {
        require(w && image && out, "missing image group creation arguments");
        x5_window::Value texture(*w), window(*w), result(*w);
        w->run(as_object(*w, image->object), "get_rid", nullptr, 0, texture);
        require(private_scene_rid_id(*w, texture), "image has no native storage RID");
        private_image_window(*w, window);
        const GDExtensionConstVariantPtr args[]{texture.data, window.data};
        w->run(w->service("RenderingServer"), "source_display_group_create", args, 2, result);


        *out = private_scene_rid_id(*w, result);
        if (*out) {
            x5_window::Value state(*w); private_image_group_state(*w, *out, state);
            require(private_image_group_field(*w, state, "image") == private_scene_rid_id(*w, texture),
                    "native group changed its actual image RID");
        }
    });
}
extern "C" int x5_private_image_group_observe_v1(x5_window *w, uint64_t id,
        x5_private_image_group_state_v1 *out, x5_win_error *error) {
    return attempt(error, [&] {
        require(w && out, "missing image group observation arguments");
        x5_window::Value state(*w); private_image_group_state(*w, id, state);
        out->image = private_image_group_field(*w, state, "image");
        out->render_target = private_image_group_field(*w, state, "render_target");
        out->camera = private_image_group_field(*w, state, "camera");
        out->scenario = private_image_group_field(*w, state, "scenario");
        out->window_viewport = private_image_group_field(*w, state, "window_viewport");
        const int64_t width = private_scene_frame_int(*w, state, "width");
        const int64_t height = private_scene_frame_int(*w, state, "height");
        require(width > 0 && height > 0 && width <= UINT32_MAX && height <= UINT32_MAX,
                "image group has invalid extent");
        out->width = static_cast<uint32_t>(width); out->height = static_cast<uint32_t>(height);
        out->ready = private_scene_frame_bool(*w, state, "ready");
        out->unorm8 = private_scene_frame_bool(*w, state, "unorm8");
        out->selected = private_scene_frame_bool(*w, state, "selected");
        out->normal_mode = private_scene_frame_int(*w, state, "normal_mode");
        private_image_frame_value(*w, state, out->frame);
    });
}
extern "C" int x5_private_image_group_draw_v1(x5_window *w, uint64_t id, const float rgba[4],
        x5_private_scene_frame_v1 *out, x5_win_error *error) {
    return attempt(error, [&] {
        require(w && id && rgba && out, "missing image group draw arguments");
        x5_window::Value group(*w), color(*w), result(*w);
        private_scene_rid(*w, group, id);
        w->color(color.data, const_cast<float *>(rgba)); color.live = true;
        const GDExtensionConstVariantPtr args[]{group.data, color.data};
        w->run(w->service("RenderingServer"), "source_display_group_draw", args, 2, result);
        private_image_frame_value(*w, result, *out);
    });
}
extern "C" int x5_private_image_group_free_v1(x5_window *w, uint64_t id, int *released, x5_win_error *error) {
    if (released) *released = 0;
    return attempt(error, [&] {
        require(w && id && released, "missing image group release arguments");
        x5_window::Value group(*w), result(*w); private_scene_rid(*w, group, id);
        const GDExtensionConstVariantPtr args[]{group.data};
        w->run(w->service("RenderingServer"), "source_display_group_free", args, 1, result);
        *released = source_display_boolean(*w, result);
    });
}
extern "C" int x5_private_image_group_target_v1(x5_window *w, uint64_t id, void *target, x5_win_error *error) {
    return attempt(error, [&] {
        require(w && id && target, "missing image target arguments");
        x5_window::Value class_name(*w), viewport_name(*w), is_node(*w), is_viewport(*w);
        mesh_string(*w, class_name, "Node3D");
        const GDExtensionConstVariantPtr type_args[]{class_name.data};
        w->run(target, "is_class", type_args, 1, is_node);
        require(source_display_boolean(*w, is_node), "image target is not an ordinary Node3D");
        mesh_string(*w, viewport_name, "Viewport");
        const GDExtensionConstVariantPtr viewport_args[]{viewport_name.data};
        w->run(target, "is_class", viewport_args, 1, is_viewport);
        require(!source_display_boolean(*w, is_viewport), "image target cannot be a Viewport");
        require(!source_display_has_meta(*w, target, private_image_group_meta), "image target is already bound");
        x5_window::Value state(*w), key(*w), group(*w), result(*w);
        private_image_group_state(*w, id, state);
        mesh_string(*w, key, private_image_group_meta); private_scene_rid(*w, group, id);
        const GDExtensionConstVariantPtr args[]{key.data, group.data};
        w->run(target, "set_meta", args, 2, result);
        const bool unorm = private_scene_frame_bool(*w, state, "unorm8");
        source_display_set_meta(*w, target, source_display_target_meta, unorm);
        source_display_set_profile(*w, target, unorm ? X5_SOURCE_DISPLAY_PROFILE_MIX_TYPED_ADD : X5_SOURCE_DISPLAY_PROFILE_DEFAULT);
        source_display_group_profile(*w, target, nullptr);
    });
}
extern "C" int x5_private_image_group_commit_v1(x5_window *w, void *target, void *instance, x5_win_error *error) {
    return attempt(error, [&] {
        require(w && target && instance, "missing image instance commit arguments");
        const uint64_t id = private_image_target_group(*w, target);
        if (!id) return;
        require(source_display_group_instance(*w, instance, target, true), "missing actual image instance");
        x5_window::Value group(*w), native(*w), result(*w); private_scene_rid(*w, group, id);
        w->run(instance, "get_instance", nullptr, 0, native);
        const GDExtensionConstVariantPtr args[]{group.data, native.data};
        w->run(w->service("RenderingServer"), "source_display_group_bind_instance", args, 2, result);
        require(source_display_boolean(*w, result), "provider refused image instance scenario");
    });
}

extern "C" int x5_private_image_group_scope_v1(x5_window *w, uint64_t id, int begin,
        const float rgba[4], int *accepted, x5_win_error *error) {
    if (accepted) *accepted = 0;
    return attempt(error, [&] {
        require(w && id && rgba && accepted, "missing image group scope arguments");
        x5_window::Value group(*w), color(*w), mode(*w), result(*w);
        private_scene_rid(*w, group, id);
        if (begin) {
            w->color(color.data, const_cast<float *>(rgba)); color.live = true;
            int64_t normal = 7; w->integer(mode.data, &normal); mode.live = true;
            const GDExtensionConstVariantPtr args[]{group.data, color.data, mode.data};
            w->run(w->service("RenderingServer"), "source_display_group_begin", args, 3, result);
        } else {
            const GDExtensionConstVariantPtr args[]{group.data};
            w->run(w->service("RenderingServer"), "source_display_group_end", args, 1, result);
        }
        *accepted = source_display_boolean(*w, result);
    });
}


extern "C" int x5_private_image_group_begin_color_v1(x5_window *w, void *target,
        uint64_t id, x5_texture *image, uint32_t packed_argb,
        x5_private_image_color_prefix_v1 *out, x5_win_error *error) {
    if (out) *out = {};
    return attempt(error, [&] {
        require(w && target && id && image && out, "missing color-only image group arguments");
        require(private_image_target_group(*w, target) == id,
                "color-only target belongs to another actual group");
        require(source_display_group_profile(*w, target, nullptr), "color-only target has no image group profile");
        x5_window::Value group(*w), window(*w), texture(*w), state(*w), packed(*w), result(*w);
        private_scene_rid(*w, group, id);
        private_image_window(*w, window);
        w->run(as_object(*w, image->object), "get_rid", nullptr, 0, texture);
        const uint64_t image_id = private_scene_rid_id(*w, texture);
        require(image_id, "color-only image has no actual native RID");
        private_image_group_state(*w, id, state);
        require(private_image_group_field(*w, state, "image") == image_id &&
                private_image_group_field(*w, state, "window_viewport") == private_scene_rid_id(*w, window),
                "color-only group changed its actual image or Window");
        require(!private_scene_frame_bool(*w, state, "selected"), "color-only group is already selected");
        int64_t word = packed_argb; w->integer(packed.data, &word); packed.live = true;
        const GDExtensionConstVariantPtr args[]{group.data, window.data, texture.data, packed.data};
        out->begin_called = 1;
        w->run(w->service("RenderingServer"), "source_display_group_begin_color", args, 4, result);
        require(w->type(result.data) == GDEXTENSION_VARIANT_TYPE_DICTIONARY,
                "color-only group prefix is not Dictionary");


        out->binding_acquired = private_scene_frame_bool(*w, result, "binding_acquired");
        out->binding_known = 1;
        out->color_clear_called = private_scene_frame_bool(*w, result, "color_clear_called");
        out->color_clear_result = private_scene_frame_bool(*w, result, "color_clear_result");
        out->color_known = 1;
        require(private_scene_frame_int(*w, result, "version") == 1 &&
                private_scene_frame_int(*w, result, "mode") == 1 &&
                private_scene_frame_int(*w, result, "packed_argb") == word &&
                private_image_group_field(*w, result, "group") == id &&
                private_image_group_field(*w, result, "requested_window_viewport") == private_scene_rid_id(*w, window) &&
                private_image_group_field(*w, result, "requested_image") == image_id,
                "color-only group returned another command identity");
        require((!out->color_clear_called || out->binding_acquired) &&
                (!out->color_clear_result || out->color_clear_called),
                "color-only group returned an impossible command prefix");
    });
}



extern "C" int x5_private_image_pixels_v1(x5_window *w, x5_texture *texture,
        uint32_t width, uint32_t height, uint8_t *out, size_t count, int32_t *format, x5_win_error *error) {
    return attempt(error, [&] {
        require(w && texture && out && format && width && height &&
                size_t(width) <= count / 4 / size_t(height) && count == size_t(width) * height * 4,
                "invalid independent image readback storage");
        x5_window::Value image(*w), rid(*w), iw(*w), ih(*w), actual(*w), bytes(*w), size(*w);
        w->run(as_object(*w, texture->object), "get_rid", nullptr, 0, rid);
        require(private_scene_rid_id(*w, rid), "independent readback lost its actual texture RID");
        const GDExtensionConstVariantPtr args[]{rid.data};


        w->run(w->service("RenderingServer"), "texture_2d_get", args, 1, image);
        void *im = as_object(*w, image);
        w->run(im, "get_width", nullptr, 0, iw);
        w->run(im, "get_height", nullptr, 0, ih);
        w->run(im, "get_format", nullptr, 0, actual);
        *format = static_cast<int32_t>(int_result(*w, actual));
        require(int_result(*w, iw) == width && int_result(*w, ih) == height && *format == 5,
                "public rendered image is not the actual same-size RGBA8 allocation");
        w->run(im, "get_data", nullptr, 0, bytes);
        require(w->type(bytes.data) == GDEXTENSION_VARIANT_TYPE_PACKED_BYTE_ARRAY, "image readback has no packed bytes");
        x5_window::Name method(*w, "size"); GDExtensionCallError call{};
        w->call(bytes.data, method.data, nullptr, 0, size.data, &call); size.live = true;
        require(call.error == GDEXTENSION_CALL_OK && uint64_t(int_result(*w, size)) == count, "image readback size mismatch");
        auto get = w->symbol<GDExtensionInterfaceVariantGetPtrInternalGetter>("variant_get_ptr_internal_getter")(GDEXTENSION_VARIANT_TYPE_PACKED_BYTE_ARRAY);
        require(get, "image readback storage getter unavailable");
        auto source = w->symbol<GDExtensionInterfacePackedByteArrayOperatorIndexConst>("packed_byte_array_operator_index_const")(get(bytes.data), 0);
        require(source, "image readback storage is empty");
        std::memcpy(out, source, count);
    });
}

extern "C" int x5_private_image_group_target_validate_v1(x5_window *w, uint64_t id,
        void *target, x5_win_error *error) {
    return attempt(error, [&] {
        require(w && w->instance && id && target, "missing image target validation owner");
        require(private_image_target_group(*w, target) == id,
                "image target changed its borrowed physical group");
        require(source_display_group_profile(*w, target, nullptr),
                "image target lost its physical profile");
    });
}
