// SPDX-License-Identifier: MIT

namespace {
void source_early_methods(x5_window &w) {
    for (const char *method : {"source_render_window_set_normal_callback_v2",
            "source_render_frame_acquire", "source_render_scope_begin_for_frame"}) {
        x5_window::Value name(w), found(w); mesh_string(w, name, method);
        const GDExtensionConstVariantPtr args[]{name.data};
        w.run(w.service("RenderingServer"), "has_method", args, 1, found);
        require(source_display_boolean(w, found), "provider lacks the actual early SOURCE frame V2 ABI");
    }
}
void source_early_size(x5_window &w, x5_window::Value &dictionary, const char *name,
        int32_t &width, int32_t &height) {
    x5_window::Value value(w); private_scene_frame_key(w, dictionary, name, value);
    require(w.type(value.data) == GDEXTENSION_VARIANT_TYPE_VECTOR2I, "early frame extent is not Vector2i");
    auto convert = w.symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_VECTOR2I);
    require(convert != nullptr, "early frame Vector2i ABI unavailable");
    int32_t xy[2]{}; convert(xy, value.data);
    width = xy[0]; height = xy[1];
}
void source_early_frame_value(x5_window &w, x5_window::Value &value, x5_source_early_frame_v2 &out) {
    require(w.type(value.data) == GDEXTENSION_VARIANT_TYPE_DICTIONARY &&
            private_scene_frame_int(w, value, "version") == 2, "unsupported early frame snapshot ABI");
    out.called = private_scene_frame_bool(w, value, "called");
    const bool known = private_scene_frame_bool(w, value, "known");
    out.completed = private_scene_frame_bool(w, value, "completed");
    out.context_matches = private_scene_frame_bool(w, value, "context_matches");
    out.window = private_image_group_field(w, value, "window_viewport");
    out.consumer = private_image_group_field(w, value, "consumer_viewport");
    out.frame_id = private_scene_frame_int(w, value, "frame_id");
    out.nonce = private_scene_frame_int(w, value, "request_nonce");
    out.acquired = private_scene_frame_bool(w, value, "acquired");
    out.released = private_scene_frame_bool(w, value, "released");
    out.release_called = private_scene_frame_bool(w, value, "release_called");
    out.release_error = private_scene_frame_int(w, value, "release_error");
    out.callback_v2 = private_scene_frame_bool(w, value, "callback_v2");
    out.acquire_recording_serial = private_scene_frame_int(w, value, "acquire_recording_serial");
    out.command_admission_attempted = private_scene_frame_bool(w, value, "command_admission_attempted");
    out.command_token = private_scene_frame_int(w, value, "command_token");
    out.window_id = private_scene_frame_int(w, value, "window_id");
    out.render_thread = private_scene_frame_int(w, value, "render_thread");
    out.gl_context = private_scene_frame_int(w, value, "gl_context");
    out.rd_device = private_scene_frame_int(w, value, "rd_device");
    out.rd_driver = private_scene_frame_int(w, value, "rd_driver");
    out.error = private_scene_frame_int(w, value, "error_code");
    source_early_size(w, value, "native_window_size", out.native_width, out.native_height);
    require(out.frame_id >= 0 && out.nonce >= 0 && out.command_token >= 0 &&
            out.acquire_recording_serial >= 0 && out.release_error >= 0 && out.error >= 0,
            "negative early frame identity or Error");
    x5_window::Value chain(w); private_scene_frame_key(w, value, "retained_chain", chain);
    const size_t count = source_provenance_array_size(w, chain, sizeof(x5_source_early_view_v2));
    std::unique_ptr<x5_source_early_view_v2[]> rows(count ? new x5_source_early_view_v2[count]{} : nullptr);
    for (size_t i = 0; i < count; ++i) {
        x5_window::Value row(w); source_provenance_row(w, chain, i, row);
        auto &entry = rows[i];
        entry.viewport = private_image_group_field(w, row, "viewport");
        entry.parent = private_image_group_field(w, row, "parent");
        entry.render_target = private_image_group_field(w, row, "render_target");
        entry.texture = private_image_group_field(w, row, "texture");
        entry.window_id = private_scene_frame_int(w, row, "window_id");
        source_early_size(w, row, "size", entry.width, entry.height);
        entry.rd_linear = private_image_group_field(w, row, "rd_linear");
        entry.rd_srgb = private_image_group_field(w, row, "rd_srgb");
        entry.rd_color = private_image_group_field(w, row, "rd_color");
        entry.rd_msaa = private_image_group_field(w, row, "rd_msaa");
        entry.gl_texture = source_provenance_bits(w, row, "gl_texture");
    }


    out.chain = rows.release(); out.chain_count = count;
    out.known = known;
}
}

extern "C" void x5_source_early_frame_v2_release(x5_source_early_frame_v2 *out) {
    if (out) {
        delete[] out->chain;
        out->chain = nullptr;
        out->chain_count = 0;
    }
}
extern "C" void x5_source_render_window_v1_release(x5_source_render_window_v1 *out) {
    if (out) x5_source_early_frame_v2_release(&out->normal.early);
}
extern "C" int x5_source_early_frame_v2_acquire(x5_window *w, uint64_t consumer, int64_t nonce,
        x5_source_early_frame_v2 *out, x5_win_error *error) {
    if (out) *out = {};
    return attempt(error, [&] {
        require(w && out && consumer && nonce > 0, "invalid early frame acquire operands");
        source_early_methods(*w);
        x5_window::Value window(*w), leaf(*w), request(*w), result(*w);
        private_image_window(*w, window);
        const uint64_t id = private_scene_rid_id(*w, window);
        require(id && id != consumer, "early WORLD consumer must be its actual child viewport");
        private_scene_rid(*w, leaf, consumer);
        w->integer(request.data, &nonce); request.live = true;
        const GDExtensionConstVariantPtr args[]{window.data, leaf.data, request.data};
        out->called = 1;
        w->run(w->service("RenderingServer"), "source_render_frame_acquire", args, 3, result);
        try {
            source_early_frame_value(*w, result, *out);
            require(out->called, "early acquire returned no reached-call evidence");
        } catch (...) {
            out->called = 1; out->known = 0;
            throw;
        }
        require(!out->known || out->window == id, "early frame snapshot belongs to another Window");
        source_frame_error(*w, result);
    });
}
