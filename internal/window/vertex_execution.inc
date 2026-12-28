// SPDX-License-Identifier: MIT

namespace {
x5_vertex_execution vertex_execution(x5_window &w) {
    require(w.instance && (w.rendering_backend == X5_RENDERER_COMPATIBILITY ||
                          w.rendering_backend == X5_RENDERER_FORWARD_PLUS),
            "vertex execution has no active renderer");
    require(w.vertex_execution_mode == X5_VERTEX_PROGRAMMABLE_ONLY,
            "vertex execution is unavailable");
    return {static_cast<uint32_t>(w.rendering_backend), w.vertex_execution_mode};
}
bool vertex_gl_binding_extension() {
    auto stringi = reinterpret_cast<PFNGLGETSTRINGIPROC>(
        gl_symbol("glGetStringi"));
    require(stringi != nullptr, "vertex binding extension query unavailable");
    GLint count = 0;
    glGetIntegerv(GL_NUM_EXTENSIONS, &count);
    require(count >= 0, "invalid vertex binding extension census");
    for (GLint i = 0; i < count; ++i) {
        const auto *name = stringi(GL_EXTENSIONS, static_cast<GLuint>(i));
        require(name != nullptr, "incomplete vertex binding extension census");
        if (std::strcmp(reinterpret_cast<const char *>(name),
                        "GL_ARB_vertex_attrib_binding") == 0)
            return true;
    }
    return false;
}
x5_vertex_input_limits vertex_input_limits(x5_window &w) {
    const auto execution = vertex_execution(w);
    x5_vertex_input_limits out{execution.backend, 0, 0};
    if (execution.backend == X5_RENDERER_FORWARD_PLUS) {
        x5_window::Value device(w);
        w.run(w.service("RenderingServer"), "get_rendering_device", nullptr, 0, device);
        auto *actual = as_object(w, device);
        out.maximum_bindings = rendering_device_limit(w, actual, "LIMIT_MAX_VERTEX_INPUT_BINDINGS");
        out.maximum_attributes = rendering_device_limit(w, actual, "LIMIT_MAX_VERTEX_INPUT_ATTRIBUTES");
        return out;
    }



    require(w.owns_gl(w.handle(3)),
            "vertex input query requires its current Window GLX context");
    x5_window::Value thread(w);
    w.run(w.service("RenderingServer"), "is_on_render_thread", nullptr, 0, thread);
    require(w.type(thread.data) == GDEXTENSION_VARIANT_TYPE_BOOL &&
                w.boolean(thread.data),
            "vertex input query requires the renderer owner thread");
    GLint major = 0, minor = 0;
    glGetIntegerv(GL_MAJOR_VERSION, &major);
    glGetIntegerv(GL_MINOR_VERSION, &minor);
    require(major > 4 || (major == 4 && minor >= 3) || vertex_gl_binding_extension(),
            "vertex input bindings require actual OpenGL4.3 or ARB_vertex_attrib_binding");
    GLint bindings = 0, attributes = 0;
    glGetIntegerv(GL_MAX_VERTEX_ATTRIB_BINDINGS, &bindings);

    glGetIntegerv(GL_MAX_VERTEX_ATTRIBS, &attributes);
    require(bindings > 0 && attributes > 0, "actual vertex input limits unavailable");
    out.maximum_bindings = static_cast<uint32_t>(bindings);
    out.maximum_attributes = static_cast<uint32_t>(attributes);
    return out;
}
}

extern "C" int x5_window_vertex_execution_v1(x5_window *w, x5_vertex_execution *out,
                                             x5_win_error *error) {
    return attempt(error, [&] {
        require(w && out, "missing vertex execution owner/result");
        *out = vertex_execution(*w);
    });
}
extern "C" int x5_window_require_vertex_execution_v1(x5_window *w, uint32_t mode,
                                                     x5_win_error *error) {
    return attempt(error, [&] {
        require(w != nullptr, "missing vertex execution owner");
        const auto actual = vertex_execution(*w);
        require(mode == actual.mode,
                "active programmable adapter does not implement software VP or fixed-function execution");


    });
}
extern "C" int x5_window_vertex_input_limits_v1(x5_window *w, x5_vertex_input_limits *out,
                                                x5_win_error *error) {
    return attempt(error, [&] {
        require(w && out, "missing vertex input owner/result");
        *out = vertex_input_limits(*w);
    });
}
extern "C" int x5_unit_mesh_data_vertex_input_v1(x5_window *expected_owner, x5_unit_mesh_data *held,
                                                 x5_vertex_input_layout *out,
                                                 x5_win_error *error) {
    return attempt(error, [&] {
        require(held && held->data && held->data->ready && out,
                "vertex declaration requires its ready physical ArrayMesh");
        auto &data = *held->data;
        auto &w = data.w;
        require(expected_owner == &w, "vertex declaration ArrayMesh belongs to another Window");
        void *mesh = as_object(w, data.mesh);
        x5_window::Value count(w), zero(w), format(w);
        w.run(mesh, "get_surface_count", nullptr, 0, count);
        require(int_result(w, count) == 1, "vertex declaration owner changed its physical surface");
        mesh_int(w, zero, 0);
        const GDExtensionConstVariantPtr args[]{zero.data};
        w.run(mesh, "surface_get_format", args, 1, format);
        const auto actual = int_result(w, format);
        x5_vertex_input_layout observed{};
        std::memcpy(&observed.array_format, &actual, sizeof(actual));
        observed.limits = vertex_input_limits(w);
        *out = observed;
    });
}
