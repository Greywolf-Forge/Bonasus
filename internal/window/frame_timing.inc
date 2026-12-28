extern "C" int x5_frame_timing(x5_window *w, int mode, x5_frame_sample *out, x5_win_error *error) {
    return attempt(error, [&] {
        const bool was_measured = w->measure_calls;

        w->measure_calls = false;
        if (out) {
            out->variant_calls = w->variant_calls;
            out->variant_ns = w->variant_ns;
        }
        w->variant_calls = w->variant_ns = 0;
        x5_window::Value loop(*w), root(*w), rid(*w);
        auto engine = w->service("Engine");
        auto server = w->service("RenderingServer");
        w->run(engine, "get_main_loop", nullptr, 0, loop);
        w->run(as_object(*w, loop), "get_root", nullptr, 0, root);
        w->run(as_object(*w, root), "get_viewport_rid", nullptr, 0, rid);
        require(w->type(rid.data) == GDEXTENSION_VARIANT_TYPE_RID, "missing root viewport RID");
        if (mode >= 0) {
            x5_window::Value enabled(*w), result(*w);
            x5_scene_arg value{};
            value.kind = X5_SCENE_BOOL;
            value.number = mode;
            arg(*w, enabled, value);
            const GDExtensionConstVariantPtr args[]{rid.data, enabled.data};
            w->run(server, "viewport_set_measure_render_time", args, 2, result);
        }
        if (!out) {
            w->measure_calls = mode != 0;
            return;
        }
        const GDExtensionConstVariantPtr args[]{rid.data};
        auto real = w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_FLOAT);
        auto read = [&](const char *method, double *number) {
            x5_window::Value value(*w);
            w->run(server, method, args, 1, value);
            require(w->type(value.data) == GDEXTENSION_VARIANT_TYPE_FLOAT, method);
            real(number, value.data);
        };
        read("viewport_get_measured_render_time_cpu", &out->cpu_ms);
        read("viewport_get_measured_render_time_gpu", &out->gpu_ms);
        x5_window::Value drawn(*w);
        w->run(engine, "get_frames_drawn", nullptr, 0, drawn);
        require(w->type(drawn.data) == GDEXTENSION_VARIANT_TYPE_INT, "missing rendered frame count");
        w->as_int(&out->drawn, drawn.data);
        x5_window::Value vsync(*w);
        w->run(w->service("DisplayServer"), "window_get_vsync_mode", nullptr, 0, vsync);
        require(w->type(vsync.data) == GDEXTENSION_VARIANT_TYPE_INT, "missing VSync readback");
        w->as_int(&out->vsync, vsync.data);
        if (was_measured) {

            auto read_info = [&](int64_t info, uint64_t *number) {
                x5_window::Value key(*w), value(*w);
                w->integer(key.data, &info);
                key.live = true;
                const GDExtensionConstVariantPtr info_args[]{key.data};
                w->run(server, "get_rendering_info", info_args, 1, value);
                require(w->type(value.data) == GDEXTENSION_VARIANT_TYPE_INT,
                        "RenderingServer.get_rendering_info did not return an integer");
                int64_t count = 0;
                w->as_int(&count, value.data);
                require(count >= 0, "RenderingServer.get_rendering_info returned a negative counter");
                *number = static_cast<uint64_t>(count);
            };
            read_info(0, &out->last_render_objects);
            read_info(1, &out->last_render_primitives);
            read_info(2, &out->last_render_draw_calls);
            read_info(3, &out->tracked_texture_incl_renderbuffer_bytes);
            read_info(4, &out->tracked_buffer_bytes);
            read_info(5, &out->tracked_total_bytes);
            read_info(6, &out->pipeline_canvas);
            read_info(7, &out->pipeline_mesh);
            read_info(8, &out->pipeline_surface);
            read_info(9, &out->pipeline_draw);
            read_info(10, &out->pipeline_specialization);
        }
        w->measure_calls = was_measured;
    });
}



extern "C" int x5_window_set_vsync_mode_v1(x5_window *w, int64_t window_id, int64_t mode,
                                         int64_t *before, int64_t *after, x5_win_error *error) {
    if (before) *before = -1;
    if (after) *after = -1;
    return attempt(error, [&] {
        require(w && before && after, "VSync setter has no actual Window or result");
        require(window_id >= 0 && mode >= 0 && mode <= 3, "invalid explicit WindowID or VSync mode");
        x5_window::Value loop(*w), root(*w);
        w->run(w->service("Engine"), "get_main_loop", nullptr, 0, loop);
        w->run(as_object(*w, loop), "get_root", nullptr, 0, root);
        const auto actual_window = as_object(*w, root);
        const auto check_window = [&] {
            x5_window::Value id(*w);
            w->run(actual_window, "get_window_id", nullptr, 0, id);
            require(w->type(id.data) == GDEXTENSION_VARIANT_TYPE_INT, "VSync WindowID is not an integer");
            int64_t actual{};
            w->as_int(&actual, id.data);
            require(actual == window_id, "VSync setter received a different actual WindowID");
        };
        check_window();
        x5_window::Value window_arg(*w), mode_arg(*w), result(*w);
        w->integer(window_arg.data, &window_id);
        window_arg.live = true;
        w->integer(mode_arg.data, &mode);
        mode_arg.live = true;
        const auto display = w->service("DisplayServer");
        const GDExtensionConstVariantPtr get_args[]{window_arg.data};
        const auto read_mode = [&](int64_t *out) {
            x5_window::Value value(*w);
            w->run(display, "window_get_vsync_mode", get_args, 1, value);
            require(w->type(value.data) == GDEXTENSION_VARIANT_TYPE_INT, "VSync readback is not an integer");
            w->as_int(out, value.data);
            require(*out >= 0 && *out <= 3, "VSync readback is outside the provider enum");
        };
        read_mode(before);
        const GDExtensionConstVariantPtr set_args[]{mode_arg.data, window_arg.data};
        w->run(display, "window_set_vsync_mode", set_args, 2, result);
        require(w->type(result.data) == GDEXTENSION_VARIANT_TYPE_NIL, "VSync setter did not return void");
        check_window();
        read_mode(after);
        require(*after == mode, "VSync readback differs from the requested mode");
    });
}
