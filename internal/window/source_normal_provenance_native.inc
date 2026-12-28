// SPDX-License-Identifier: MIT


namespace {
uint64_t source_provenance_bits(x5_window &w, x5_window::Value &d, const char *key) {

    return static_cast<uint64_t>(private_scene_frame_int(w, d, key));
}
int64_t source_provenance_index(x5_window &w, x5_window::Value &d, const char *key) {
    const int64_t value = private_scene_frame_int(w, d, key);
    require(value >= 0, "negative provenance counter/index");
    return value;
}
uint32_t source_provenance_u32(x5_window &w, x5_window::Value &d, const char *key) {
    const int64_t value = private_scene_frame_int(w, d, key);
    require(value >= 0 && uint64_t(value) <= UINT32_MAX, "provenance integer is outside uint32");
    return static_cast<uint32_t>(value);
}
uint32_t source_provenance_literal(x5_window &w, x5_window::Value &d,
        const char *key, const char *expected) {
    require(source_frame_string(w, d, key) == expected, "provenance string namespace mismatch");
    return 1;
}
size_t source_provenance_array_size(x5_window &w, x5_window::Value &array, size_t item_size) {
    require(w.type(array.data) == GDEXTENSION_VARIANT_TYPE_ARRAY, "provenance rows are not Array");
    x5_window::Name method(w, "size");
    x5_window::Value count(w);
    GDExtensionCallError error{};
    w.call(array.data, method.data, nullptr, 0, count.data, &error); count.live = true;
    require(error.error == GDEXTENSION_CALL_OK && w.type(count.data) == GDEXTENSION_VARIANT_TYPE_INT,
            "provenance array size is unavailable");
    const int64_t n = int_result(w, count);
    require(n >= 0 && uint64_t(n) <= SIZE_MAX / item_size, "provenance array allocation overflows");
    return static_cast<size_t>(n);
}
void source_provenance_row(x5_window &w, x5_window::Value &array, size_t index, x5_window::Value &row) {
    GDExtensionBool valid{}, outside{};
    w.symbol<GDExtensionInterfaceVariantGetIndexed>("variant_get_indexed")(
            array.data, static_cast<int64_t>(index), row.data, &valid, &outside);
    row.live = true;
    require(valid && !outside && w.type(row.data) == GDEXTENSION_VARIANT_TYPE_DICTIONARY,
            "provenance row is not Dictionary");
}
bool source_provenance_optional_key(x5_window &w, x5_window::Value &d,
        const char *name, x5_window::Value &out) {
    x5_window::Value key(w);
    mesh_string(w, key, name);
    GDExtensionBool valid{};
    w.symbol<GDExtensionInterfaceVariantGetKeyed>("variant_get_keyed")(
            d.data, key.data, out.data, &valid);
    out.live = true;
    return valid;
}
void source_provenance_dependency_path(x5_window &w, x5_window::Value &d,
        x5_source_normal_sample_v1 &out) {
    x5_window::Value complete(w), path(w);
    const bool has_complete = source_provenance_optional_key(w, d, "dependency_path_complete", complete);
    const bool has_path = source_provenance_optional_key(w, d, "dependency_path", path);
    require(has_complete == has_path, "normal dependency path has only one optional field");
    if (!has_path) return;
    require(w.type(complete.data) == GDEXTENSION_VARIANT_TYPE_BOOL,
            "normal dependency path completeness is not BOOL");
    const size_t count = source_provenance_array_size(w, path, sizeof(x5_source_normal_dependency_edge_v1));
    std::unique_ptr<x5_source_normal_dependency_edge_v1[]> edges(
            count ? new x5_source_normal_dependency_edge_v1[count]{} : nullptr);
    for (size_t i = 0; i < count; ++i) {
        x5_window::Value edge(w);
        source_provenance_row(w, path, i, edge);
        edges[i].from_command_index = source_provenance_index(w, edge, "from_command_index");
        edges[i].to_command_index = source_provenance_index(w, edge, "to_command_index");
        edges[i].node_index = source_provenance_index(w, edge, "node_index");
    }
    out.dependency_path_present = 1;
    out.dependency_path_complete = w.boolean(complete.data) != 0;
    out.dependency_path_count = count;
    out.dependency_path = edges.release();
}
void source_provenance_producer(x5_window &w, x5_window::Value &d, x5_source_normal_producer_v1 &out) {
    require(w.type(d.data) == GDEXTENSION_VARIANT_TYPE_DICTIONARY, "provenance record is not Dictionary");
    const bool known = private_scene_frame_bool(w, d, "known");
    require(known, "producer write is unavailable");
    out.backend = source_provenance_literal(w, d, "backend", "forward-clustered-rd");
    out.context = source_provenance_bits(w, d, "context");
    out.owner = source_provenance_bits(w, d, "owner");
    out.generation = source_provenance_index(w, d, "generation");
    out.scope_token = source_provenance_index(w, d, "scope_token");
    out.command_owner = source_provenance_bits(w, d, "command_owner");
    out.command_frame = source_provenance_index(w, d, "command_frame");
    out.command_index = source_provenance_index(w, d, "command_index");
    out.texture = source_provenance_bits(w, d, "texture");
    out.view = source_provenance_bits(w, d, "view");
    out.rd_texture = private_image_group_field(w, d, "rd_texture");
    out.tracker = source_provenance_bits(w, d, "tracker");
    out.mip = source_provenance_u32(w, d, "mip");
    out.layer = source_provenance_u32(w, d, "layer");
    out.window_viewport = private_image_group_field(w, d, "window_viewport");
    out.format = source_provenance_u32(w, d, "format");
    out.format_namespace = source_provenance_literal(w, d, "format_namespace", "RD_DATA_FORMAT");
    require(out.generation > 0 && out.scope_token > 0, "producer recording/token is not positive");
    out.known = known;
}
void source_provenance_sample(x5_window &w, x5_window::Value &d, x5_source_normal_sample_v1 &out) {
    require(w.type(d.data) == GDEXTENSION_VARIANT_TYPE_DICTIONARY, "provenance record is not Dictionary");
    const bool known = private_scene_frame_bool(w, d, "known");
    out.dependency_added = private_scene_frame_bool(w, d, "dependency_added");
    out.command_owner = source_provenance_bits(w, d, "command_owner");
    out.command_frame = source_provenance_index(w, d, "command_frame");
    out.command_index = source_provenance_index(w, d, "command_index");
    out.producer_command_index = source_provenance_index(w, d, "producer_command_index");
    out.dependency_node_index = private_scene_frame_int(w, d, "dependency_node_index");
    out.command_stages = source_provenance_bits(w, d, "command_stages");
    out.texture = source_provenance_bits(w, d, "texture");
    out.view = source_provenance_bits(w, d, "view");
    out.rd_texture = private_image_group_field(w, d, "rd_texture");
    out.tracker = source_provenance_bits(w, d, "tracker");
    out.dependency_tracker = source_provenance_bits(w, d, "dependency_tracker");
    out.window_viewport = private_image_group_field(w, d, "window_viewport");
    out.consumer_viewport = private_image_group_field(w, d, "consumer_viewport");
    out.consumer_render_target = private_image_group_field(w, d, "consumer_render_target");
    require(out.consumer_viewport && out.consumer_render_target,
            "normal sample lost its actual consumer viewport or render target");
    out.uniform_set = private_image_group_field(w, d, "uniform_set");
    out.uniform_set_driver = source_provenance_bits(w, d, "uniform_set_driver");
    out.shader = private_image_group_field(w, d, "shader");
    out.shader_driver = source_provenance_bits(w, d, "shader_driver");
    out.pipeline = private_image_group_field(w, d, "pipeline");
    out.pipeline_driver = source_provenance_bits(w, d, "pipeline_driver");
    out.draw_index = source_provenance_index(w, d, "draw_index");
    out.indirect = private_scene_frame_bool(w, d, "indirect");
    out.set_index = source_provenance_u32(w, d, "set_index");
    out.binding = source_provenance_u32(w, d, "binding");
    out.array_index = source_provenance_u32(w, d, "array_index");
    out.mip = source_provenance_u32(w, d, "mip");
    out.layer = source_provenance_u32(w, d, "layer");
    out.mip_count = source_provenance_u32(w, d, "mip_count");
    out.layer_count = source_provenance_u32(w, d, "layer_count");
    out.format = source_provenance_u32(w, d, "format");
    out.fallback = private_scene_frame_bool(w, d, "fallback");
    out.same_image = private_scene_frame_bool(w, d, "same_image");
    out.format_namespace = source_provenance_literal(w, d, "format_namespace", "RD_DATA_FORMAT");
    source_provenance_dependency_path(w, d, out);
    require(out.dependency_node_index >= 0 ||
            (out.dependency_path_present && !out.dependency_added && out.dependency_node_index == -1),
            "negative provenance counter/index");
    out.known = known;
}
void source_provenance_material_entry(x5_window &w, x5_window::Value &d, x5_source_normal_material_entry_v1 &out) {
    require(w.type(d.data) == GDEXTENSION_VARIANT_TYPE_DICTIONARY, "provenance record is not Dictionary");
    const bool known = private_scene_frame_bool(w, d, "known");
    out.binding = source_provenance_u32(w, d, "binding");
    out.array_index = source_provenance_u32(w, d, "array_index");
    out.rd_texture = private_image_group_field(w, d, "rd_texture");
    out.texture = source_provenance_bits(w, d, "texture");
    out.view = source_provenance_bits(w, d, "view");
    out.tracker = source_provenance_bits(w, d, "tracker");
    out.root_tracker = source_provenance_bits(w, d, "root_tracker");
    out.mip = source_provenance_u32(w, d, "mip");
    out.layer = source_provenance_u32(w, d, "layer");
    out.mip_count = source_provenance_u32(w, d, "mip_count");
    out.layer_count = source_provenance_u32(w, d, "layer_count");
    out.format = source_provenance_u32(w, d, "format");
    out.format_namespace = source_provenance_literal(w, d, "format_namespace", "RD_DATA_FORMAT");
    out.fallback = private_scene_frame_bool(w, d, "fallback");
    const std::string name = source_frame_string(w, d, "parameter_name");
    std::unique_ptr<char[]> name_bytes(name.empty() ? nullptr : new char[name.size()]);
    if (!name.empty()) std::memcpy(name_bytes.get(), name.data(), name.size());
    out.parameter_name_bytes = name.size();
    out.parameter_name = name_bytes.release();
    out.known = known;
}

struct source_sample_rows_delete {
    size_t count;
    void operator()(x5_source_normal_sample_v1 *rows) const {
        if (rows) {
            for (size_t i = 0; i < count; ++i) delete[] rows[i].dependency_path;
            delete[] rows;
        }
    }
};

struct source_material_rows_delete {
    size_t count;
    void operator()(x5_source_normal_material_entry_v1 *rows) const {
        if (rows) {
            for (size_t i = 0; i < count; ++i) delete[] rows[i].parameter_name;
            delete[] rows;
        }
    }
};



void source_provenance_draw(x5_window &w, x5_window::Value &result, x5_source_normal7_draw_v1 &out) {
    attempt(&out.provenance_error, [&] {
        require(private_scene_frame_bool(w, result, "provenance_known"),
                "normal7 producer provenance is unavailable");
        const std::string error = source_frame_string(w, result, "provenance_error");
        require(error.empty(), error.c_str());
        x5_window::Value producer(w);
        private_scene_frame_key(w, result, "producer_write", producer);
        source_provenance_producer(w, producer, out.producer);
        require(out.producer.scope_token == out.token && out.producer.window_viewport == out.window,
                "normal7 producer changed its requested Window/token");
        out.provenance_known = 1;
    });
}
}

extern "C" void x5_source_normal_provenance_dispose(x5_source_normal_provenance_v1 *out) {
    if (!out) return;
    source_sample_rows_delete{out->sample_count}(out->samples);
    out->samples = nullptr; out->sample_count = 0; out->known = 0;
}
extern "C" void x5_source_normal_material_binding_dispose(x5_source_normal_material_binding_v1 *out) {
    if (!out) return;
    source_material_rows_delete{out->binding_count}(out->bindings);
    out->bindings = nullptr; out->binding_count = 0; out->known = 0;
}

extern "C" int x5_source_normal_provenance(x5_window *w, int64_t token, uint64_t group,
        x5_source_normal_provenance_v1 *out, x5_win_error *error) {
    if (out) *out = {};
    return attempt(error, [&] {
        require(w && out && token > 0 && group, "invalid normal provenance receiver");
        x5_window::Value window(*w), nt(*w), ng(*w), result(*w);
        private_image_window(*w, window);
        out->window = private_scene_rid_id(*w, window);
        out->token = token; out->group = group;
        mesh_int(*w, nt, token); private_scene_rid(*w, ng, group);
        const GDExtensionConstVariantPtr args[]{window.data, nt.data, ng.data};
        out->called = 1;
        w->run(w->service("RenderingServer"), "source_display_group_get_normal_provenance", args, 3, result);
        source_frame_error(*w, result);
        source_frame_version(*w, result);
        require(private_scene_frame_bool(*w, result, "known"), "normal provenance is unknown");
        require(private_image_group_field(*w, result, "requested_window_viewport") == out->window &&
                private_scene_frame_int(*w, result, "requested_token") == token &&
                private_image_group_field(*w, result, "group") == group,
                "normal provenance changed its receiver");
        out->image = private_image_group_field(*w, result, "image");
        x5_window::Value producer(*w), samples(*w);
        private_scene_frame_key(*w, result, "producer_write", producer);
        source_provenance_producer(*w, producer, out->producer);
        require(out->producer.window_viewport == out->window && out->producer.scope_token == token,
                "normal producer changed its Window/token");
        private_scene_frame_key(*w, result, "sampled_dependencies", samples);
        const size_t count = source_provenance_array_size(*w, samples, sizeof(x5_source_normal_sample_v1));
        std::unique_ptr<x5_source_normal_sample_v1[], source_sample_rows_delete> rows(
                count ? new x5_source_normal_sample_v1[count]{} : nullptr, source_sample_rows_delete{count});
        for (size_t i = 0; i < count; ++i) {
            x5_window::Value row(*w); source_provenance_row(*w, samples, i, row);
            source_provenance_sample(*w, row, rows[i]);
        }
        out->samples = rows.release(); out->sample_count = count;
        out->known = 1;
    });
}

extern "C" int x5_source_normal_material_binding(x5_window *w, int64_t token, uint64_t material,
        x5_source_normal_material_binding_v1 *out, x5_win_error *error) {
    if (out) *out = {};
    return attempt(error, [&] {
        require(w && out && token > 0 && material, "invalid normal material receiver");
        x5_window::Value window(*w), nt(*w), nm(*w), result(*w);
        private_image_window(*w, window);
        const uint64_t window_id = private_scene_rid_id(*w, window);
        mesh_int(*w, nt, token); private_scene_rid(*w, nm, material);
        const GDExtensionConstVariantPtr args[]{window.data, nt.data, nm.data};
        out->called = 1;
        w->run(w->service("RenderingServer"), "source_material_get_normal_binding", args, 3, result);
        source_frame_error(*w, result);
        source_frame_version(*w, result);
        require(private_scene_frame_bool(*w, result, "known"), "normal material binding is unknown");
        out->expectation_only = private_scene_frame_bool(*w, result, "expectation_only");
        out->material = private_image_group_field(*w, result, "material");
        out->window_viewport = private_image_group_field(*w, result, "window_viewport");
        out->scope_token = source_provenance_index(*w, result, "scope_token");
        require(out->expectation_only && out->material == material && out->window_viewport == window_id &&
                out->scope_token == token, "normal material binding changed its receiver");
        out->context = source_provenance_bits(*w, result, "context");
        out->owner = source_provenance_bits(*w, result, "owner");
        out->generation = source_provenance_index(*w, result, "generation");
        out->command_owner = source_provenance_bits(*w, result, "command_owner");
        out->command_frame = source_provenance_index(*w, result, "command_frame");
        out->uniform_set = private_image_group_field(*w, result, "uniform_set");
        out->uniform_set_driver = source_provenance_bits(*w, result, "uniform_set_driver");
        out->layout_format = source_provenance_u32(*w, result, "layout_format");
        out->layout_shader = private_image_group_field(*w, result, "layout_shader");
        out->set_index = source_provenance_u32(*w, result, "set_index");
        x5_window::Value bindings(*w);
        private_scene_frame_key(*w, result, "sampled_bindings", bindings);
        const size_t count = source_provenance_array_size(*w, bindings, sizeof(x5_source_normal_material_entry_v1));
        std::unique_ptr<x5_source_normal_material_entry_v1[], source_material_rows_delete> rows(
                count ? new x5_source_normal_material_entry_v1[count]{} : nullptr, source_material_rows_delete{count});
        for (size_t i = 0; i < count; ++i) {
            x5_window::Value row(*w); source_provenance_row(*w, bindings, i, row);
            source_provenance_material_entry(*w, row, rows[i]);
        }
        out->bindings = rows.release(); out->binding_count = count;
        out->known = 1;
    });
}

extern "C" int x5_source_viewport_target_v1(x5_window *w, void *viewport,
        uint64_t *port, uint64_t *target, x5_win_error *e) {
    return attempt(e, [&] {
        require(w && viewport && port && target, "missing source viewport observation");
        x5_window::Value window(*w), root(*w), rid(*w), render_target(*w);
        w->run(viewport, "get_window", nullptr, 0, window);
        require(as_object(*w, window) == presentation_root(*w, root), "source viewport belongs to a different Window");
        private_scene_viewport_rid(*w, viewport, rid);
        const GDExtensionConstVariantPtr args[]{rid.data};
        w->run(w->service("RenderingServer"), "viewport_get_render_target", args, 1, render_target);
        *port = private_scene_rid_id(*w, rid);
        *target = private_scene_rid_id(*w, render_target);
    });
}
