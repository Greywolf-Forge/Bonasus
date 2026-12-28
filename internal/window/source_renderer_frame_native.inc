// SPDX-License-Identifier: MIT

namespace {
void source_early_frame_value(x5_window&, x5_window::Value&, x5_source_early_frame_v2&);
void source_early_methods(x5_window&);
bool source_frame_optional_key(x5_window &w, x5_window::Value &dictionary,
        const char *name, x5_window::Value &out) {
    require(w.type(dictionary.data) == GDEXTENSION_VARIANT_TYPE_DICTIONARY,
            "source command scope result is not Dictionary");
    x5_window::Value key(w); mesh_string(w, key, name);
    GDExtensionBool valid{};
    w.symbol<GDExtensionInterfaceVariantGetKeyed>("variant_get_keyed")(
            dictionary.data, key.data, out.data, &valid);
    out.live = true;
    return valid != 0;
}
std::string source_frame_string(x5_window &w, x5_window::Value &dictionary, const char *name) {
    x5_window::Value value(w); private_scene_frame_key(w, dictionary, name, value);
    require(w.type(value.data) == GDEXTENSION_VARIANT_TYPE_STRING, "source scope field is not String");
    auto convert = w.symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_STRING);
    auto drop = w.symbol<GDExtensionInterfaceVariantGetPtrDestructor>(
            "variant_get_ptr_destructor")(GDEXTENSION_VARIANT_TYPE_STRING);
    auto utf8 = w.symbol<GDExtensionInterfaceStringToUtf8Chars>("string_to_utf8_chars");
    require(convert && drop, "source scope String ABI unavailable");
    alignas(void *) unsigned char text[sizeof(void *)]{};
    convert(text, value.data);
    std::unique_ptr<void, decltype(drop)> owned(text, drop);
    const auto size = utf8(text, nullptr, 0);
    require(size >= 0, "source scope String length is invalid");
    std::string result(static_cast<size_t>(size), '\0');
    require(utf8(text, result.data(), size) == size, "source scope String conversion failed");
    return result;
}
void source_frame_error(x5_window &w, x5_window::Value &dictionary) {
    const std::string message = source_frame_string(w, dictionary, "error");
    if (!message.empty()) throw std::runtime_error(message);
}
void source_frame_version(x5_window &w, x5_window::Value &dictionary) {
    require(w.type(dictionary.data) == GDEXTENSION_VARIANT_TYPE_DICTIONARY &&
            private_scene_frame_int(w, dictionary, "version") == 1, "unsupported physical scope ABI");
}
void source_frame_methods(x5_window &w) {
    const char *methods[]{"source_render_window_get_state", "source_render_scope_begin",
        "source_render_scope_observe", "source_render_scope_end",
        "source_display_group_begin_color_scoped", "source_display_group_end_scoped"};
    void *server = w.service("RenderingServer");
    for (const char *method : methods) {
        x5_window::Value name(w), found(w); mesh_string(w, name, method);
        const GDExtensionConstVariantPtr args[]{name.data};
        w.run(server, "has_method", args, 1, found);
        require(source_display_boolean(w, found), "provider lacks the actual physical source scope ABI");
    }
}
void source_frame_identity(x5_window &w, x5_window::Value &dictionary, x5_source_render_identity_v1 &out) {
    out.window = private_image_group_field(w, dictionary, "window_viewport");
    out.render_target = private_image_group_field(w, dictionary, "default_render_target");
    out.texture = private_image_group_field(w, dictionary, "default_texture");
    out.window_id = private_scene_frame_int(w, dictionary, "window_id");
    out.render_thread = private_scene_frame_int(w, dictionary, "render_thread");
    out.gl_context = private_scene_frame_int(w, dictionary, "gl_context");
    const int64_t width = private_scene_frame_int(w, dictionary, "width");
    const int64_t height = private_scene_frame_int(w, dictionary, "height");
    require(width > 0 && height > 0 && width <= UINT32_MAX && height <= UINT32_MAX,
            "source scope lost actual Window dimensions");
    out.width = static_cast<uint32_t>(width); out.height = static_cast<uint32_t>(height);
    const std::string backend = source_frame_string(w, dictionary, "backend");
    require(backend == "gl_compatibility" || backend == "rd", "source scope backend is unavailable");
    out.backend = backend == "rd" ? X5_RENDERER_FORWARD_PLUS : X5_RENDERER_COMPATIBILITY;
    require(out.backend == w.rendering_backend && out.window && out.render_target && out.texture &&
            out.window_id >= 0 && out.render_thread, "source scope has an invalid native Window identity");
}
void source_frame_rd_value(x5_window &w, x5_window::Value &value, int backend, x5_source_render_rd_v1 &out) {
    require(w.type(value.data) == GDEXTENSION_VARIANT_TYPE_DICTIONARY, "scope RD witness is not Dictionary");
    if (backend != X5_RENDERER_FORWARD_PLUS) return;
    out.matches = private_scene_frame_bool(w, value, "matches");
    out.device = private_scene_frame_int(w, value, "device");
    out.driver = private_scene_frame_int(w, value, "driver");
    out.active_token = private_scene_frame_int(w, value, "active_token");
    out.recording_open = private_scene_frame_bool(w, value, "recording_open");
    out.recording_serial = private_scene_frame_int(w, value, "recording_serial");
    out.frame_slot = private_scene_frame_int(w, value, "frame_slot");
    out.frames_drawn = private_scene_frame_int(w, value, "frames_drawn");
    out.command_buffer = private_scene_frame_int(w, value, "command_buffer");
    out.draw_list = private_scene_frame_bool(w, value, "draw_list_active");
    out.compute_list = private_scene_frame_bool(w, value, "compute_list_active");
    out.raytracing_list = private_scene_frame_bool(w, value, "raytracing_list_active");
    out.color_permit = private_scene_frame_bool(w, value, "color_permit");
    out.geometry_permit = private_scene_frame_bool(w, value, "geometry_permit");
    out.frame_submission_failed = private_scene_frame_bool(w, value, "frame_submission_failed");
    out.rejected_frame_drained = private_scene_frame_bool(w, value, "rejected_frame_drained");
    out.pinned_resources = private_scene_frame_int(w, value, "pinned_resource_count");
    x5_window::Value hold(w), pins(w), matches(w), command(w);
    const bool present = source_frame_optional_key(w, value, "frame_hold_token", hold);
    require(source_frame_optional_key(w, value, "frame_hold_pinned_resource_count", pins) == present &&
            source_frame_optional_key(w, value, "frame_hold_matches", matches) == present &&
            source_frame_optional_key(w, value, "command_frame_hold", command) == present,
            "incomplete early frame RD observation");
    if (present) {
        out.frame_hold_token = private_scene_frame_int(w, value, "frame_hold_token");
        out.frame_hold_pins = private_scene_frame_int(w, value, "frame_hold_pinned_resource_count");
        out.frame_hold_matches = private_scene_frame_bool(w, value, "frame_hold_matches");
        out.command_frame_hold = private_scene_frame_int(w, value, "command_frame_hold");
        require(out.frame_hold_token >= 0 && out.frame_hold_pins >= 0 && out.command_frame_hold >= 0,
                "invalid early frame RD identity");
        out.frame_hold_known = 1;
    }
}
void source_frame_rd(x5_window &w, x5_window::Value &dictionary, int backend, x5_source_render_rd_v1 &out) {
    x5_window::Value value(w); private_scene_frame_key(w, dictionary, "rd", value);
    source_frame_rd_value(w, value, backend, out);
}

void source_normal_frame_value(x5_window &w, x5_window::Value &dictionary, x5_source_normal_frame_v1 &out) {
    x5_window::Value value(w);
    if (!source_frame_optional_key(w, dictionary, "normal", value)) return;
    out.available = 1;
    require(w.type(value.data) == GDEXTENSION_VARIANT_TYPE_DICTIONARY, "normal enclosing is not Dictionary");
    out.version = private_scene_frame_int(w, value, "version");
    require(out.version == 1 || out.version == 2, "unsupported normal enclosing ABI");
    if (out.version == 2) {
        out.begin_called = private_scene_frame_bool(w, value, "begin_called");
        out.begin_returned = private_scene_frame_bool(w, value, "begin_returned");
        out.begin_error_known = private_scene_frame_bool(w, value, "begin_error_known");
        out.begin_error = private_scene_frame_int(w, value, "begin_error");
        out.cleanup_after_frame_end = private_scene_frame_bool(w, value, "cleanup_after_frame_end");
        out.cleanup_gl_called = private_scene_frame_bool(w, value, "cleanup_gl_called");
        out.cleanup_gl_returned = private_scene_frame_bool(w, value, "cleanup_gl_returned");
        require(out.begin_error >= 0, "invalid early BEGIN error");
        x5_window::Value frame(w); private_scene_frame_key(w, value, "frame", frame);
        source_early_frame_value(w, frame, out.early);
    }
    out.registered = private_scene_frame_bool(w, value, "registered");
    out.active = private_scene_frame_bool(w, value, "active");
    out.callback_called = private_scene_frame_bool(w, value, "callback_called");
    out.callback_returned = private_scene_frame_bool(w, value, "callback_returned");
    out.callback_error_known = private_scene_frame_bool(w, value, "callback_error_known");
    out.physical_released = private_scene_frame_bool(w, value, "physical_released");
    out.ordinary_entered = private_scene_frame_bool(w, value, "ordinary_draw_entered");
    out.ordinary_returned = private_scene_frame_bool(w, value, "ordinary_draw_returned");
    out.end_called = private_scene_frame_bool(w, value, "end_called");
    out.end_returned = private_scene_frame_bool(w, value, "end_returned");
    out.end_error_known = private_scene_frame_bool(w, value, "end_error_known");
    out.frame_end_called = private_scene_frame_bool(w, value, "frame_end_called");
    out.frame_end_returned = private_scene_frame_bool(w, value, "frame_end_returned");
    out.cleanup_pending = private_scene_frame_bool(w, value, "cleanup_pending");
    out.cleanup_called = private_scene_frame_bool(w, value, "cleanup_called");
    out.cleanup_returned = private_scene_frame_bool(w, value, "cleanup_returned");
    out.terminal_called = private_scene_frame_bool(w, value, "terminal_called");
    out.terminal_returned = private_scene_frame_bool(w, value, "terminal_returned");
    out.terminal_drained = private_scene_frame_bool(w, value, "terminal_drained");
    out.terminal_error = private_scene_frame_int(w, value, "terminal_error");
    out.display_known = private_scene_frame_bool(w, value, "display_known");
    out.phase = private_scene_frame_int(w, value, "phase");
    out.error = private_scene_frame_int(w, value, "error");
    out.callback_error = private_scene_frame_int(w, value, "callback_error");
    out.token = private_scene_frame_int(w, value, "token");
    out.nonce = private_scene_frame_int(w, value, "request_nonce");
    out.window_id = private_scene_frame_int(w, value, "window_id");
    out.render_thread = private_scene_frame_int(w, value, "render_thread");
    out.gl_context = private_scene_frame_int(w, value, "gl_context");
    out.recording_serial = private_scene_frame_int(w, value, "recording_serial");
    out.end_error = private_scene_frame_int(w, value, "end_error");
    out.cleanup_error = private_scene_frame_int(w, value, "cleanup_error");
    out.window = private_image_group_field(w, value, "window_viewport");
    out.render_target = private_image_group_field(w, value, "default_render_target");
    out.texture = private_image_group_field(w, value, "default_texture");
    require(out.phase >= 0 && out.phase <= 2 && out.error >= 0 &&
            out.callback_error >= 0 && out.end_error >= 0 && out.cleanup_error >= 0 && out.terminal_error >= 0 &&
            out.token >= 0 && out.nonce >= 0, "invalid normal enclosing result prefix");
    if (out.cleanup_called && w.rendering_backend == X5_RENDERER_FORWARD_PLUS) {
        x5_window::Value before(w); private_scene_frame_key(w, value, "recording_before", before);
        source_frame_rd_value(w, before, w.rendering_backend, out.recording_before);
        if (out.cleanup_returned) {
            x5_window::Value after(w); private_scene_frame_key(w, value, "recording_after", after);
            source_frame_rd_value(w, after, w.rendering_backend, out.recording_after);
        }
    }
    if (out.display_known) {
        x5_window::Value display(w); private_scene_frame_key(w, value, "display", display);
        out.display.token = private_scene_frame_int(w, display, "token");
        out.display.window_id = private_scene_frame_int(w, display, "window_id");
        out.display.backend = private_scene_frame_int(w, display, "backend");
        out.display.failure = private_scene_frame_int(w, display, "failure");
        out.display.window = private_image_group_field(w, display, "viewport");
        out.display.target = private_image_group_field(w, display, "target");
        out.display.blit = private_scene_frame_bool(w, display, "blit");
        out.display.submitted = private_scene_frame_bool(w, display, "submitted");
        out.display.fence_submitted = private_scene_frame_bool(w, display, "fence_submitted");
        out.display.swap_called = private_scene_frame_bool(w, display, "swap_called");
        out.display.present_accepted = private_scene_frame_bool(w, display, "present_accepted");
        out.display.previous_present = private_scene_frame_bool(w, display, "previous_present");
        out.display.suboptimal = private_scene_frame_bool(w, display, "suboptimal");
        require(out.display.token >= 0 && x5_source_display_backend_valid(out.display.backend) &&
                out.display.failure >= 0 && out.display.failure <= 15, "invalid typed W1 display result");
    }
    out.known = 1;
}

void source_frame_selection(x5_window &w, x5_window::Value &dictionary,
        uint64_t &group, uint64_t &image, uint64_t &target) {
    group = private_image_group_field(w, dictionary, "selected_group");
    image = private_image_group_field(w, dictionary, "selected_image");
    target = private_image_group_field(w, dictionary, "selected_render_target");
}
void source_frame_record(x5_window &w, x5_window::Value &dictionary, x5_source_render_scope_v1 &out) {
    out.token = private_scene_frame_int(w, dictionary, "token");
    out.nonce = private_scene_frame_int(w, dictionary, "request_nonce");
    require(out.token > 0 && out.nonce > 0, "physical scope token/nonce is invalid");
    x5_window::Value frame(w), consumer(w);
    const bool early = source_frame_optional_key(w, dictionary, "frame_id", frame);
    require(source_frame_optional_key(w, dictionary, "consumer_viewport", consumer) == early,
            "scope has an incomplete early frame identity");
    if (early) {
        out.frame_id = private_scene_frame_int(w, dictionary, "frame_id");
        out.consumer = private_image_group_field(w, dictionary, "consumer_viewport");
        require(out.frame_id >= 0 && ((out.frame_id == 0) == (out.consumer == 0)),
                "scope has an invalid early frame identity");
    }
    source_frame_identity(w, dictionary, out.identity);
    out.active = private_scene_frame_bool(w, dictionary, "active");
    out.closed = private_scene_frame_bool(w, dictionary, "closed");
    out.begin_completed = private_scene_frame_bool(w, dictionary, "begin_completed");
    out.end_called = private_scene_frame_bool(w, dictionary, "end_called");
    out.end_completed = private_scene_frame_bool(w, dictionary, "end_completed");
    out.context_matches = private_scene_frame_bool(w, dictionary, "context_matches");
    out.command_permit_active = private_scene_frame_bool(w, dictionary, "command_permit_active");
    out.pinned_resources = private_scene_frame_int(w, dictionary, "pinned_resource_count");
    source_frame_selection(w, dictionary, out.selected_group, out.selected_image, out.selected_render_target);
    source_frame_rd(w, dictionary, out.identity.backend, out.rd);
    require(out.active != out.closed && (!out.end_completed || (out.closed && out.end_called)),
            "physical scope returned an impossible lifetime prefix");
    out.known = 1;
}
}

extern "C" int x5_source_render_window_v1_read(x5_window *w, x5_source_render_window_v1 *out, x5_win_error *error) {
    if (out) *out = {};
    return attempt(error, [&] {
        require(w && out, "missing physical Window scope observation arguments");
        source_frame_methods(*w);
        out->available = 1;
        x5_window::Value window(*w), result(*w);
        private_image_window(*w, window);
        const uint64_t id = private_scene_rid_id(*w, window);
        const GDExtensionConstVariantPtr args[]{window.data};
        w->run(w->service("RenderingServer"), "source_render_window_get_state", args, 1, result);
        source_frame_version(*w, result);
        require(private_image_group_field(*w, result, "requested_window_viewport") == id,
                "physical Window observation changed its requested receiver");
        source_normal_frame_value(*w, result, out->normal);
        if (!private_scene_frame_bool(*w, result, "known")) {
            source_frame_error(*w, result);
            return;
        }
        source_frame_identity(*w, result, out->identity);
        require(out->identity.window == id, "physical Window observation belongs to another viewport");
        out->backend_ready = private_scene_frame_bool(*w, result, "backend_ready");
        out->physical_scope_active = private_scene_frame_bool(*w, result, "physical_scope_active");
        out->token = private_scene_frame_int(*w, result, "scope_token");
        out->nonce = private_scene_frame_int(*w, result, "request_nonce");
        source_frame_selection(*w, result, out->selected_group, out->selected_image, out->selected_render_target);
        source_frame_rd(*w, result, out->identity.backend, out->rd);
        x5_window::Value closed(*w), token(*w);
        private_scene_frame_key(*w, result, "last_closed", closed);
        if (source_frame_optional_key(*w, closed, "token", token)) {
            source_frame_record(*w, closed, out->last_closed);
            require(out->last_closed.closed && out->last_closed.end_completed &&
                    out->last_closed.identity.window == id, "last-closed scope is not an accepted matching end");
        }
        out->known = 1;
        source_frame_error(*w, result);
    });
}

extern "C" int x5_source_render_scope_v1_call(x5_window *w, int operation, int64_t argument,
        x5_source_render_scope_v1 *out, x5_win_error *error) {
    if (out) *out = {};
    return attempt(error, [&] {
        require(w && out && operation >= 0 && operation <= 3 && argument > 0,
                "invalid physical scope operation or argument");
        const bool begin = operation == 0 || operation == 3;
        const char *methods[]{"source_render_scope_begin", "source_render_scope_observe", "source_render_scope_end", "source_render_scope_begin_for_frame"};
        x5_window::Value window(*w), token(*w), result(*w);
        private_image_window(*w, window);
        const uint64_t id = private_scene_rid_id(*w, window);
        w->integer(token.data, &argument); token.live = true;
        const GDExtensionConstVariantPtr args[]{window.data, token.data};
        out->called = 1;
        w->run(w->service("RenderingServer"), methods[operation], args, 2, result);
        source_frame_version(*w, result);
        require(private_scene_frame_bool(*w, result, "called") &&
                private_image_group_field(*w, result, "requested_window_viewport") == id,
                "scope result changed its called physical receiver");
        const int64_t requested = private_scene_frame_int(*w, result, "requested_token");
        out->completed = private_scene_frame_bool(*w, result, "completed");
        if (!private_scene_frame_bool(*w, result, "known")) {
            require(requested == (begin ? 0 : argument), "unknown scope changed its requested token");
            source_frame_error(*w, result);
            return;
        }
        const int64_t actual = private_scene_frame_int(*w, result, "token");
        if (actual == 0) {
            const int64_t nonce = private_scene_frame_int(*w, result, "request_nonce");
            require(begin && requested == 0 && !out->completed &&
                    !private_scene_frame_bool(*w, result, "active") &&
                    !private_scene_frame_bool(*w, result, "begin_completed") &&
                    nonce > 0 && (operation != 0 || nonce == argument),
                    "scope no-acquisition refusal has an invalid identity");
            out->nonce = nonce; out->known = 1;
        } else {
            require(requested == actual && (begin || actual == argument),
                    "scope snapshot changed its requested token");
            source_frame_record(*w, result, *out);
            require(out->identity.window == id &&
                    (operation == 0 ? out->nonce == argument : (operation == 3 ? out->frame_id == argument : out->token == argument)),
                    "scope result is foreign to its Window/request");
        }
        source_frame_error(*w, result);
    });
}

extern "C" int x5_source_render_color_v1_begin(x5_window *w, int64_t token, uint64_t group,
        uint64_t image, uint32_t packed_argb, x5_source_render_color_v1 *out, x5_win_error *error) {
    if (out) *out = {};
    return attempt(error, [&] {
        require(w && out && token > 0 && group && image, "invalid scoped color arguments");
        x5_window::Value window(*w), native_token(*w), native_group(*w), native_image(*w), packed(*w), result(*w);
        private_image_window(*w, window);
        const uint64_t window_id = private_scene_rid_id(*w, window);
        private_scene_rid(*w, native_group, group); private_scene_rid(*w, native_image, image);
        w->integer(native_token.data, &token); native_token.live = true;
        int64_t word = packed_argb; w->integer(packed.data, &word); packed.live = true;
        const GDExtensionConstVariantPtr args[]{window.data, native_token.data, native_group.data, native_image.data, packed.data};
        out->called = out->prefix.begin_called = 1;
        w->run(w->service("RenderingServer"), "source_display_group_begin_color_scoped", args, 5, result);
        source_frame_version(*w, result);
        require(private_scene_frame_int(*w, result, "mode") == 1 &&
                private_image_group_field(*w, result, "group") == group &&
                private_image_group_field(*w, result, "requested_window_viewport") == window_id &&
                private_image_group_field(*w, result, "requested_image") == image &&
                private_scene_frame_int(*w, result, "packed_argb") == word &&
                private_scene_frame_bool(*w, result, "called"), "scoped color returned another command");
        out->token = private_scene_frame_int(*w, result, "scope_token");
        out->nonce = private_scene_frame_int(*w, result, "request_nonce");
        out->scope_matches = private_scene_frame_bool(*w, result, "scope_matches");
        require(out->token == token, "scoped color changed its command token");
        out->prefix.binding_acquired = private_scene_frame_bool(*w, result, "binding_acquired");
        require(!out->prefix.binding_acquired || (out->scope_matches && out->nonce > 0),
                "color binding has no matched command scope");


        out->prefix.binding_known = 1;
        out->prefix.color_clear_called = private_scene_frame_bool(*w, result, "color_clear_called");
        out->prefix.color_clear_result = private_scene_frame_bool(*w, result, "color_clear_result");
        out->prefix.color_known = 1;
        require((!out->prefix.color_clear_called || out->prefix.binding_acquired) &&
                (!out->prefix.color_clear_result || out->prefix.color_clear_called),
                "scoped color returned an impossible clear prefix");
        out->command_finished = private_scene_frame_bool(*w, result, "scope_command_finished");
        out->completed = private_scene_frame_bool(*w, result, "completed");
        out->known = private_scene_frame_bool(*w, result, "known");
        require(!out->completed || (out->known && out->prefix.binding_acquired &&
                out->prefix.color_clear_result && out->command_finished), "inconsistent scoped color completion");
        source_frame_error(*w, result);
    });
}

extern "C" int x5_source_render_group_v1_end(x5_window *w, int64_t token, uint64_t group,
        x5_source_render_group_end_v1 *out, x5_win_error *error) {
    if (out) *out = {};
    return attempt(error, [&] {
        require(w && out && token > 0 && group, "invalid scoped group end arguments");
        x5_window::Value window(*w), native_token(*w), native_group(*w), result(*w);
        private_image_window(*w, window);
        const uint64_t window_id = private_scene_rid_id(*w, window);
        private_scene_rid(*w, native_group, group);
        w->integer(native_token.data, &token); native_token.live = true;
        const GDExtensionConstVariantPtr args[]{window.data, native_token.data, native_group.data};
        out->called = 1;
        w->run(w->service("RenderingServer"), "source_display_group_end_scoped", args, 3, result);
        source_frame_version(*w, result);
        require(private_scene_frame_bool(*w, result, "called") &&
                private_image_group_field(*w, result, "requested_window_viewport") == window_id &&
                private_image_group_field(*w, result, "group") == group, "group end changed its physical receiver");
        out->token = private_scene_frame_int(*w, result, "scope_token");
        out->nonce = private_scene_frame_int(*w, result, "request_nonce");
        out->scope_matches = private_scene_frame_bool(*w, result, "scope_matches");
        require(out->token == token, "group end changed its physical command token");
        const bool end_called = private_scene_frame_bool(*w, result, "end_called");
        const bool end_completed = private_scene_frame_bool(*w, result, "end_completed");
        const bool completed = private_scene_frame_bool(*w, result, "completed");
        const bool known = private_scene_frame_bool(*w, result, "known");
        require(!end_completed || (end_called && out->scope_matches && out->nonce > 0),
                "group end returned an impossible matched prefix");
        require(!completed || (known && end_completed), "inconsistent group end completion");


        out->end_called = end_called;
        out->end_completed = end_completed;
        out->completed = completed;
        out->known = known;
        source_frame_error(*w, result);
    });
}


namespace {
struct SourceNormalBinding { x5_window *window; uintptr_t listener; };
void source_normal_callback_call(void *opaque, const GDExtensionConstVariantPtr *args,
        GDExtensionInt count, GDExtensionVariantPtr result, GDExtensionCallError *error) noexcept {
    error->error = GDEXTENSION_CALL_ERROR_INVALID_ARGUMENT;
    error->argument = 0;
    error->expected = GDEXTENSION_VARIANT_TYPE_INT;
    if (!opaque || !result || !args || count != 1 || !args[0]) return;
    const auto &binding = *static_cast<SourceNormalBinding *>(opaque);
    if (!binding.window || !binding.listener) return;
    try {
        auto &w = *binding.window;
        require(w.type(args[0]) == GDEXTENSION_VARIANT_TYPE_INT, "normal callback phase is not INT");
        auto convert = w.symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
                "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_INT);
        require(convert != nullptr, "normal callback INT ABI unavailable");
        int64_t phase = 0;
        convert(&phase, const_cast<void *>(args[0]));
        int64_t code = x5_go_window_source_normal(binding.listener, phase);
        w.integer(result, &code);
        error->error = GDEXTENSION_CALL_OK;
    } catch (...) {


    }
}
void source_normal_methods(x5_window &w) {
    for (const char *method : {"source_render_window_set_normal_callback",
            "source_render_window_cleanup_normal_frame"}) {
        x5_window::Value name(w), found(w); mesh_string(w, name, method);
        const GDExtensionConstVariantPtr args[]{name.data};
        w.run(w.service("RenderingServer"), "has_method", args, 1, found);
        require(source_display_boolean(w, found), "provider lacks returning normal frame ABI");
    }
}
}

static int source_normal_callback_set(x5_window *w, uintptr_t listener,
        int *called, x5_win_error *error, bool early) {
    if (called) *called = 0;
    return attempt(error, [&] {
        require(w && called, "missing normal callback registration arguments");
        source_normal_methods(*w);
        if (early) source_early_methods(*w);
        auto convert = w->symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>(
                "get_variant_from_type_constructor")(GDEXTENSION_VARIANT_TYPE_CALLABLE);
        auto drop = w->symbol<GDExtensionInterfaceVariantGetPtrDestructor>(
                "variant_get_ptr_destructor")(GDEXTENSION_VARIANT_TYPE_CALLABLE);
        require(convert && drop, "normal Callable ABI unavailable");
        alignas(std::max_align_t) std::byte raw[32]{};
        if (listener) {
            auto construct = w->symbol<GDExtensionInterfaceCallableCustomCreate2>("callable_custom_create2");
            GDExtensionCallableCustomInfo2 info{};
            info.callable_userdata = new SourceNormalBinding{w, listener};
            info.token = w;
            info.call_func = source_normal_callback_call;
            info.free_func = [](void *p) { delete static_cast<SourceNormalBinding *>(p); };
            construct(raw, &info);
        } else {
            auto construct = w->symbol<GDExtensionInterfaceVariantGetPtrConstructor>(
                    "variant_get_ptr_constructor")(GDEXTENSION_VARIANT_TYPE_CALLABLE, 0);
            require(construct != nullptr, "empty Callable ABI unavailable");
            construct(raw, nullptr);
        }
        std::unique_ptr<void, decltype(drop)> owned(raw, drop);
        x5_window::Value window(*w), callable(*w), result(*w);
        private_image_window(*w, window);
        convert(callable.data, raw); callable.live = true;
        const GDExtensionConstVariantPtr args[]{window.data, callable.data};
        *called = 1;
        w->run(w->service("RenderingServer"), early ? "source_render_window_set_normal_callback_v2" : "source_render_window_set_normal_callback", args, 2, result);
        require(w->type(result.data) == GDEXTENSION_VARIANT_TYPE_INT &&
                int_result(*w, result) == 0, "provider refused normal callback registration");
    });
}
extern "C" int x5_source_normal_callback_v1_set(x5_window *w, uintptr_t listener, int *called, x5_win_error *error) {
    return source_normal_callback_set(w, listener, called, error, false);
}
extern "C" int x5_source_normal_callback_v2_set(x5_window *w, uintptr_t listener, int *called, x5_win_error *error) {
    return source_normal_callback_set(w, listener, called, error, true);
}
extern "C" int x5_source_normal_cleanup_v1(x5_window *w, x5_win_error *error) {
    return attempt(error, [&] {
        require(w, "missing normal cleanup Window");
        x5_window::Value window(*w), result(*w);
        private_image_window(*w, window);
        const GDExtensionConstVariantPtr args[]{window.data};
        w->run(w->service("RenderingServer"), "source_render_window_cleanup_normal_frame", args, 1, result);
        require(w->type(result.data) == GDEXTENSION_VARIANT_TYPE_INT &&
                int_result(*w, result) == 0, "provider refused failed normal cleanup");
    });
}
