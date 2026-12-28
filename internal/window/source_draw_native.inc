// SPDX-License-Identifier: MIT


namespace {
void source_draw_key(x5_window &w, x5_window::Value &dictionary, const char *name,
        x5_window::Value &value) {
    x5_window::Value key(w);
    mesh_string(w, key, name);
    GDExtensionBool valid{};
    w.symbol<GDExtensionInterfaceVariantSetKeyed>("variant_set_keyed")(
        dictionary.data, key.data, value.data, &valid);
    require(valid, "source draw field rejected");
}
void source_draw_int(x5_window &w, x5_window::Value &dictionary, const char *name, int64_t number) {
    x5_window::Value value(w);
    mesh_int(w, value, number);
    source_draw_key(w, dictionary, name, value);
}
void source_draw_camera(x5_window &w, x5_window::Value &dictionary,
        const x5_source_draw_operation_v1 &operation) {
    auto make = w.symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>(
        "get_variant_from_type_constructor");
    x5_window::Value view(w), projection(w), viewport(w), orthogonal(w);

    const float *v = operation.view;
    float rows[12]{v[0], v[3], v[6], v[1], v[4], v[7],
        v[2], v[5], v[8], v[9], v[10], v[11]};
    make(GDEXTENSION_VARIANT_TYPE_TRANSFORM3D)(view.data, rows);
    view.live = true;
    make(GDEXTENSION_VARIANT_TYPE_PROJECTION)(projection.data, const_cast<float *>(operation.projection));
    projection.live = true;
    make(GDEXTENSION_VARIANT_TYPE_RECT2I)(viewport.data, const_cast<int32_t *>(operation.viewport));
    viewport.live = true;
    private_scene_bool(w, orthogonal, operation.orthogonal != 0);
    source_draw_key(w, dictionary, "view", view);
    source_draw_key(w, dictionary, "projection", projection);
    source_draw_key(w, dictionary, "viewport", viewport);
    source_draw_key(w, dictionary, "orthogonal", orthogonal);
}
}

extern "C" int x5_source_stencil_state_v1(x5_window *w, int operation, uint32_t state,
        uint32_t value, uint32_t observed[3], int *accepted, x5_win_error *error) {
    if (accepted) *accepted = 0;
    if (observed) std::fill(observed, observed + 3, 0u);
    return attempt(error, [&] {
        require(w && observed && accepted && operation >= 0 && operation <= 2,
                "invalid source stencil state operation");
        void *server = w->service("RenderingServer");
        x5_window::Value result(*w), snapshot(*w), count(*w);
        bool applied = true;
        if (operation == 0) {
            x5_window::Value key(*w), word(*w);
            mesh_int(*w, key, state);
            mesh_int(*w, word, value);
            const GDExtensionConstVariantPtr args[]{key.data, word.data};
            w->run(server, "source_stencil_state_write", args, 2, result);
            require(w->type(result.data) == GDEXTENSION_VARIANT_TYPE_BOOL,
                    "source stencil write returned a non-BOOL result");
            applied = w->boolean(result.data) != 0;
        } else if (operation == 2) {
            w->run(server, "source_stencil_state_invalidate", nullptr, 0, result);
        }
        w->run(server, "source_stencil_state_observe", nullptr, 0, snapshot);
        require(w->type(snapshot.data) == GDEXTENSION_VARIANT_TYPE_PACKED_INT64_ARRAY,
                "source stencil observation has no typed native values");
        x5_window::Name size(*w, "size");
        GDExtensionCallError call_error{};
        w->call(snapshot.data, size.data, nullptr, 0, count.data, &call_error);
        count.live = true;
        require(call_error.error == GDEXTENSION_CALL_OK && w->type(count.data) == GDEXTENSION_VARIANT_TYPE_INT &&
                int_result(*w, count) == 3, "source stencil observation has a different layout");
        auto indexed = w->symbol<GDExtensionInterfaceVariantGetIndexed>("variant_get_indexed");
        for (int i = 0; i < 3; ++i) {
            x5_window::Value word(*w);
            GDExtensionBool valid{}, outside{};
            indexed(snapshot.data, i, word.data, &valid, &outside);
            word.live = true;
            require(valid && !outside && w->type(word.data) == GDEXTENSION_VARIANT_TYPE_INT,
                    "source stencil observation lost a field");
            const int64_t number = int_result(*w, word);
            require(number >= 0 && uint64_t(number) <= UINT32_MAX,
                    "source stencil observation is outside uint32");
            observed[i] = uint32_t(number);
        }
        require((observed[0] & ~3u) == 0, "source stencil observation has unknown validity bits");
        if (operation == 2) require(observed[0] == 0, "source stencil withdrawal did not complete");
        *accepted = applied;
    });
}




static bool source_snapshot_matches(x5_window &w, void *instance, void *writer, void *copy) {
    if (!copy || copy == writer) return false;
    x5_window::Value installed(w), retained(w);
    w.run(instance, "get_material_override", nullptr, 0, installed);
    if (source_display_nullable_object(w, installed) != copy ||
        !source_display_read_meta(w, instance, "_x5_source_draw_writer_material", retained) ||
        source_display_nullable_object(w, retained) != writer) return false;
    for (void *m : {writer, copy}) {
        x5_window::Value next(w);
        w.run(m, "get_next_pass", nullptr, 0, next);
        if (source_display_nullable_object(w, next)) return false;
    }
    x5_window::Value shader(w), prior(w), priority(w), old_priority(w), layout(w);
    w.run(writer, "get_shader", nullptr, 0, shader);
    w.run(copy, "get_shader", nullptr, 0, prior);
    void *program = as_object(w, shader);
    if (source_display_nullable_object(w, prior) != program) return false;
    w.run(writer, "get_render_priority", nullptr, 0, priority);
    w.run(copy, "get_render_priority", nullptr, 0, old_priority);
    if (int_result(w, priority) != int_result(w, old_priority)) return false;
    if (!source_display_read_meta(w, program, "_x5_uniform_names_v1", layout) ||
        w.type(layout.data) != GDEXTENSION_VARIANT_TYPE_ARRAY) return false;
    auto indexed = w.symbol<GDExtensionInterfaceVariantGetIndexed>("variant_get_indexed");
    x5_window::Value count(w);
    GDExtensionCallError error{};
    w.call(layout.data, w.intern("size").data, nullptr, 0, count.data, &error);
    count.live = true;
    require(error.error == GDEXTENSION_CALL_OK, "source snapshot layout size failed");
    const auto length = int_result(w, count);
    require(length >= 0 && length <= INT32_MAX, "invalid source snapshot layout size");


    auto &getter = w.intern("get_shader_parameter");
    for (int64_t j = 0; j < length; ++j) {
        x5_window::Value name(w), a(w), b(w), equal(w);
        GDExtensionBool valid{}, outside{};
        indexed(layout.data, j, name.data, &valid, &outside);
        name.live = true;
        require(valid && !outside, "source snapshot uniform is missing");
        const GDExtensionConstVariantPtr get[]{name.data};
        w.run_on(retained, getter, "get_shader_parameter", get, 1, a);
        w.run_on(installed, getter, "get_shader_parameter", get, 1, b);
        auto type = w.type(a.data);
        if (type != w.type(b.data) || type >= GDEXTENSION_VARIANT_TYPE_DICTIONARY) return false;
        w.evaluate(GDEXTENSION_VARIANT_OP_EQUAL, a.data, b.data, equal.data, &valid);
        equal.live = true;
        if (!valid || !source_display_boolean(w, equal)) return false;
    }
    return true;
}



extern "C" int x5_source_draw_material_snapshot_v3(x5_window *w, uint64_t object_id,
        void *source_material, int isolated, uint64_t candidate_id, uint64_t *snapshot_id, uint64_t *materials_created, x5_win_error *error) {
    if (snapshot_id) *snapshot_id = 0;
    if (materials_created) *materials_created = 0;
    return attempt(error, [&] {
        require(w && object_id && source_material && snapshot_id && materials_created, "missing source material snapshot operands");
        auto resolve = w->symbol<GDExtensionInterfaceObjectGetInstanceFromId>("object_get_instance_from_id");
        void *instance = resolve(object_id);
        require(instance, "source snapshot instance has retired");
        if (candidate_id && source_snapshot_matches(*w, instance, source_material, resolve(candidate_id))) {
            *snapshot_id = candidate_id;
            return;
        }



        if (isolated) {
            x5_window::Value next(*w);
            w->run(source_material, "get_next_pass", nullptr, 0, next);
            if (!source_display_nullable_object(*w, next)) {
                x5_window::Value actual(*w), identity(*w);
                w->run(instance, "get_material_override", nullptr, 0, actual);
                require(as_object(*w, actual) == source_material, "isolated material lost its instance");
                w->run(source_material, "get_instance_id", nullptr, 0, identity);
                auto id = uint64_t(int_result(*w, identity));
                require(id && resolve(id) == source_material, "isolated material lost its identity");
                *snapshot_id = id;
                return;
            }
        }
        std::vector<std::unique_ptr<x5_window::Value>> copies;
        std::vector<uint64_t> seen;
        void *current = source_material;
        while (current) {
            x5_window::Value type(*w), is_shader(*w), identity(*w);
            mesh_string(*w, type, "ShaderMaterial");
            const GDExtensionConstVariantPtr type_args[]{type.data};
            w->run(current, "is_class", type_args, 1, is_shader);
            require(w->type(is_shader.data) == GDEXTENSION_VARIANT_TYPE_BOOL && w->boolean(is_shader.data),
                    "source snapshot requires its actual ShaderMaterial chain");
            w->run(current, "get_instance_id", nullptr, 0, identity);


            const uint64_t id = uint64_t(int_result(*w, identity));
            require(id != 0 && resolve(id) == current && std::find(seen.begin(), seen.end(), id) == seen.end(),
                    "cyclic or retired source material chain");
            seen.push_back(id);

            auto copy = std::make_unique<x5_window::Value>(*w);
            instantiate_resource(*w, "ShaderMaterial", *copy);
            ++*materials_created;
            void *material = as_object(*w, *copy);
            x5_window::Value shader(*w), priority(*w), assigned(*w), prioritized(*w);
            w->run(current, "get_shader", nullptr, 0, shader);
            void *shader_object = as_object(*w, shader);
            const GDExtensionConstVariantPtr selected[]{shader.data};
            w->run(material, "set_shader", selected, 1, assigned);
            w->run(current, "get_render_priority", nullptr, 0, priority);
            const GDExtensionConstVariantPtr priority_args[]{priority.data};
            w->run(material, "set_render_priority", priority_args, 1, prioritized);



            x5_window::Value layout(*w), cached_names(*w), descriptors(*w), count(*w);
            const bool cached = source_display_read_meta(*w, shader_object, "_x5_uniform_names_v1", cached_names);
            auto &uniforms = cached ? cached_names : descriptors;
            if (!cached)
                w->run(shader_object, "get_shader_uniform_list", nullptr, 0, uniforms);
            require(w->type(uniforms.data) == GDEXTENSION_VARIANT_TYPE_ARRAY, "source shader uniform list is not an Array");
            x5_window::Name size(*w, "size");
            GDExtensionCallError call_error{};
            w->call(uniforms.data, size.data, nullptr, 0, count.data, &call_error);
            count.live = true;
            require(call_error.error == GDEXTENSION_CALL_OK && w->type(count.data) == GDEXTENSION_VARIANT_TYPE_INT,
                    "source uniform list size failed");
            const int64_t length = int_result(*w, count);
            require(length >= 0 && length <= INT32_MAX, "source uniform list exceeds native storage");
            auto indexed = w->symbol<GDExtensionInterfaceVariantGetIndexed>("variant_get_indexed");
            if (!cached) packed(*w, GDEXTENSION_VARIANT_TYPE_ARRAY, size_t(length), layout);
            x5_window::Value writer(*w);
            w->object(writer.data, &current);
            writer.live = true;
            auto &getter = w->intern("get_shader_parameter");
            auto &setter = w->intern("set_shader_parameter");
            for (int64_t j = 0; j < length; ++j) {
                x5_window::Value descriptor(*w), name(*w), value(*w), result(*w);
                GDExtensionBool valid{}, outside{};
                auto &entry = cached ? name : descriptor;
                indexed(uniforms.data, j, entry.data, &valid, &outside);
                entry.live = true;
                require(valid && !outside, "source uniform entry is missing");
                if (!cached) {
                    require(w->type(descriptor.data) == GDEXTENSION_VARIANT_TYPE_DICTIONARY,
                            "source uniform descriptor is missing");
                    mesh_readback_key(*w, descriptor, "name", name);
                    (void)mesh_readback_integer(*w, descriptor, "type");


                    if (w->type(name.data) == GDEXTENSION_VARIANT_TYPE_STRING) {
                        x5_window::Value key(*w);
                        const GDExtensionConstVariantPtr text[]{name.data};
                        GDExtensionCallError ec{};
                        w->symbol<GDExtensionInterfaceVariantConstruct>("variant_construct")(
                            GDEXTENSION_VARIANT_TYPE_STRING_NAME, key.data, text, 1, &ec);
                        key.live = true;
                        require(ec.error == GDEXTENSION_CALL_OK, "source uniform name conversion failed");
                        mesh_slot(*w, layout, int(j), key);
                    } else {
                        mesh_slot(*w, layout, int(j), name);
                    }
                }
                require(w->type(name.data) == GDEXTENSION_VARIANT_TYPE_STRING ||
                        w->type(name.data) == GDEXTENSION_VARIANT_TYPE_STRING_NAME, "source uniform has no name");
                const GDExtensionConstVariantPtr get[]{name.data};
                w->run_on(writer, getter, "get_shader_parameter", get, 1, value);


                const GDExtensionConstVariantPtr set[]{name.data, value.data};
                w->run_on(*copy, setter, "set_shader_parameter", set, 2, result);
            }
            if (!cached) {
                x5_window::Value stored(*w);
                const GDExtensionConstVariantPtr meta[]{bridge_field_key(*w, "_x5_uniform_names_v1"), layout.data};
                w->run(shader_object, "set_meta", meta, 2, stored);
            }
            if (!copies.empty()) {
                x5_window::Value linked(*w);
                const GDExtensionConstVariantPtr next[]{copy->data};
                w->run(as_object(*w, *copies.back()), "set_next_pass", next, 1, linked);
            }
            copies.push_back(std::move(copy));
            x5_window::Value next(*w);
            w->run(current, "get_next_pass", nullptr, 0, next);
            current = source_display_nullable_object(*w, next);
        }
        require(!copies.empty(), "source snapshot has no primary material");


        x5_window::Value key(*w), original(*w), retained(*w), assigned(*w), actual(*w), id(*w);
        mesh_string(*w, key, "_x5_source_draw_writer_material");
        w->object(original.data, &source_material);
        original.live = true;
        const GDExtensionConstVariantPtr meta[]{key.data, original.data};
        w->run(instance, "set_meta", meta, 2, retained);
        const GDExtensionConstVariantPtr material[]{copies.front()->data};
        w->run(instance, "set_material_override", material, 1, assigned);
        w->run(instance, "get_material_override", nullptr, 0, actual);
        require(as_object(*w, actual) == as_object(*w, *copies.front()), "source material snapshot was not installed");
        w->run(as_object(*w, actual), "get_instance_id", nullptr, 0, id);
        const uint64_t actual_id = uint64_t(int_result(*w, id));
        require(actual_id != 0 && resolve(actual_id) == as_object(*w, *copies.front()),
                "source material snapshot has no ObjectDB identity");
        *snapshot_id = actual_id;
    });
}



static void encode_source_draw_operations(x5_window *w,
        const x5_source_draw_operation_v1 *operations, size_t operation_count,
        const x5_source_draw_instance_v1 *instances, size_t instance_count,
        x5_window::Value &list) {
    require(w && (operations || operation_count == 0) && (instances || instance_count == 0),
            "missing source operation values");
    require(operation_count <= INT32_MAX && instance_count <= INT32_MAX &&
            (operation_count != 0 || instance_count == 0), "source operation values exceed storage");
    packed(*w, GDEXTENSION_VARIANT_TYPE_ARRAY, operation_count, list);
    auto resolve = w->symbol<GDExtensionInterfaceObjectGetInstanceFromId>("object_get_instance_from_id");
    for (size_t i = 0; i < operation_count; ++i) {
        const auto &operation = operations[i];
        require(operation.kind <= 1 && operation.occurrence <= INT64_MAX &&
            operation.first_instance <= instance_count &&
            operation.instance_count <= instance_count - operation.first_instance,
            "invalid source draw publication range");
        x5_window::Value command(*w);
        packed(*w, GDEXTENSION_VARIANT_TYPE_DICTIONARY, 0, command);
        source_draw_int(*w, command, "kind", operation.kind);
        source_draw_int(*w, command, "occurrence", operation.occurrence);
        if (operation.kind == 1) {
            require(operation.instance_count == 0, "source clear contains instances");
            x5_window::Value depth(*w);
            x5_scene_arg value{};
            value.kind = X5_SCENE_REAL;
            value.real = operation.clear_depth;
            arg(*w, depth, value);
            source_draw_key(*w, command, "depth", depth);
            source_draw_int(*w, command, "mask", operation.clear_mask);
            source_draw_int(*w, command, "stencil", operation.clear_stencil);
        } else {
            require(operation.source_camera <= 1, "unknown source camera mode");
            x5_window::Value source_camera(*w);
            private_scene_bool(*w, source_camera, operation.source_camera != 0);
            source_draw_key(*w, command, "source_camera", source_camera);
            if (operation.source_camera) {
                source_draw_camera(*w, command, operation);
            }
            x5_window::Value rids(*w), stencils(*w), materials(*w);
            packed(*w, GDEXTENSION_VARIANT_TYPE_ARRAY, operation.instance_count, rids);
            packed(*w, GDEXTENSION_VARIANT_TYPE_ARRAY, operation.instance_count, stencils);
            packed(*w, GDEXTENSION_VARIANT_TYPE_ARRAY, operation.instance_count, materials);
            for (uint32_t j = 0; j < operation.instance_count; ++j) {
                const auto &instance = instances[operation.first_instance + j];
                require(instance.object_id != 0, "source draw instance has no ObjectDB identity");
                void *node = resolve(instance.object_id);
                require(node, "source draw instance was retired before publication");
                x5_window::Value rid(*w), words(*w);
                w->run(node, "get_instance", nullptr, 0, rid);
                require(private_scene_rid_id(*w, rid) != 0, "source draw instance has no rendering RID");
                void *material = resolve(instance.material_id);
                require(material, "source occurrence lost its completed material snapshot");
                x5_window::Value actual(*w), material_rid(*w);
                w->run(node, "get_material_override", nullptr, 0, actual);
                require(source_display_nullable_object(*w, actual) == material,
                    "source occurrence material changed after its completed snapshot");
                w->run(material, "get_rid", nullptr, 0, material_rid);
                require(private_scene_rid_id(*w, material_rid) != 0, "source snapshot has no material RID");
                mesh_slot(*w, materials, j, material_rid);
                packed(*w, GDEXTENSION_VARIANT_TYPE_PACKED_INT64_ARRAY, 11, words);
                for (int k = 0; k < 11; ++k) {
                    x5_window::Value word(*w);
                    mesh_int(*w, word, instance.stencil[k]);
                    mesh_slot(*w, words, k, word);
                }
                mesh_slot(*w, rids, j, rid);
                mesh_slot(*w, stencils, j, words);
            }
            source_draw_key(*w, command, "instances", rids);
            source_draw_key(*w, command, "stencils", stencils);
            source_draw_key(*w, command, "materials", materials);
        }
        mesh_slot(*w, list, static_cast<int>(i), command);
    }
}

static int source_draw_sequence_v1(x5_window *w, void *viewport, uint64_t group,
        const x5_source_draw_operation_v1 *operations, size_t operation_count,
        const x5_source_draw_instance_v1 *instances, size_t instance_count,
        int *accepted, x5_win_error *error) {
    if (accepted) *accepted = 0;
    return attempt(error, [&] {
        require(w && ((viewport != nullptr) != (group != 0)) && accepted && (operations || operation_count == 0) &&
            (instances || instance_count == 0), "missing source draw publication arguments");
        require(operation_count <= INT32_MAX && instance_count <= INT32_MAX,
            "source draw publication exceeds native Array index storage");
        x5_window::Value target(*w), list(*w), result(*w);
        const char *method = group ? "source_display_group_set_draw_sequence" : "viewport_set_source_draw_sequence";
        if (group) private_scene_rid(*w, target, group);
        else private_scene_viewport_rid(*w, viewport, target);



        x5_window::Value empty(*w), available(*w);
        packed(*w, GDEXTENSION_VARIANT_TYPE_ARRAY, 0, empty);
        const GDExtensionConstVariantPtr admit[]{target.data, empty.data};
        w->run(w->service("RenderingServer"), method, admit, 2, available);
        require(w->type(available.data) == GDEXTENSION_VARIANT_TYPE_BOOL && w->boolean(available.data),
            "source draw publication conflicts with an unconsumed physical packet");
        if (operation_count == 0) {
            require(instance_count == 0, "empty source operation publication contains instances");
            *accepted = 1;
            return;
        }
        encode_source_draw_operations(w, operations, operation_count, instances, instance_count, list);
        const GDExtensionConstVariantPtr args[]{target.data, list.data};
        w->run(w->service("RenderingServer"), method, args, 2, result);
        require(w->type(result.data) == GDEXTENSION_VARIANT_TYPE_BOOL,
            "source draw receiver returned a non-BOOL result");
        *accepted = w->boolean(result.data) != 0;
    });
}

extern "C" int x5_source_draw_sequence_v1(x5_window *w, void *viewport,
        const x5_source_draw_operation_v1 *operations, size_t operation_count,
        const x5_source_draw_instance_v1 *instances, size_t instance_count,
        int *accepted, x5_win_error *error) {
    return source_draw_sequence_v1(w, viewport, 0, operations, operation_count,
            instances, instance_count, accepted, error);
}
extern "C" int x5_source_draw_group_sequence_v1(x5_window *w, uint64_t group,
        const x5_source_draw_operation_v1 *operations, size_t operation_count,
        const x5_source_draw_instance_v1 *instances, size_t instance_count,
        int *accepted, x5_win_error *error) {
    return source_draw_sequence_v1(w, nullptr, group, operations, operation_count,
            instances, instance_count, accepted, error);
}




static void source_normal7_group(x5_window &w, uint64_t group, uint64_t window,
        uint64_t &image, uint64_t &target, x5_private_scene_frame_v1 &frame) {
    x5_window::Value state(w);
    private_image_group_state(w, group, state);
    require(private_image_group_field(w, state, "window_viewport") == window &&
            private_scene_frame_bool(w, state, "ready") &&
            private_scene_frame_bool(w, state, "selected") &&
            private_scene_frame_int(w, state, "normal_mode") == 7,
            "normal7 lost its actual selected group");
    image = private_image_group_field(w, state, "image");
    target = private_image_group_field(w, state, "render_target");
    require(image && target, "normal7 lost its physical image/target");
    private_image_frame_value(w, state, frame);
}

extern "C" int x5_source_normal7_begin(x5_window *w, int64_t token, uint64_t group,
        uint64_t image, uint32_t packed_argb, float depth, uint32_t stencil,
        x5_source_normal7_begin_v1 *out, x5_win_error *error) {
    if (out) *out = {};
    return attempt(error, [&] {
        require(w && out && token > 0 && group && image, "invalid scoped normal7 begin");
        x5_window::Value window(*w), nt(*w), ng(*w), ni(*w), color(*w), z(*w), st(*w), result(*w);
        private_image_window(*w, window);
        const uint64_t window_id = private_scene_rid_id(*w, window);
        private_scene_rid(*w, ng, group); private_scene_rid(*w, ni, image);
        mesh_int(*w, nt, token); mesh_int(*w, color, packed_argb); mesh_int(*w, st, stencil);
        x5_scene_arg depth_arg{}; depth_arg.kind = X5_SCENE_REAL; depth_arg.real = depth;
        arg(*w, z, depth_arg);
        const GDExtensionConstVariantPtr args[]{window.data, nt.data, ng.data, ni.data, color.data, z.data, st.data};
        auto &c = out->color;
        c.called = c.prefix.begin_called = 1;
        w->run(w->service("RenderingServer"), "source_display_group_begin_normal_scoped", args, 7, result);
        source_frame_version(*w, result);
        require(private_scene_frame_int(*w, result, "mode") == 7 &&
                private_scene_frame_bool(*w, result, "called") &&
                private_image_group_field(*w, result, "requested_window_viewport") == window_id &&
                private_image_group_field(*w, result, "group") == group &&
                private_image_group_field(*w, result, "requested_image") == image &&
                private_scene_frame_int(*w, result, "packed_argb") == packed_argb &&
                private_scene_frame_int(*w, result, "source_clear_stencil") == stencil,
                "normal7 begin returned another command");
        x5_window::Value returned_depth(*w);
        private_scene_frame_key(*w, result, "source_clear_depth", returned_depth);
        require(w->type(returned_depth.data) == GDEXTENSION_VARIANT_TYPE_FLOAT, "normal7 depth is not FLOAT");
        double actual_depth{};
        auto real = w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>("get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_FLOAT);
        require(real, "normal7 FLOAT ABI unavailable");
        real(&actual_depth, returned_depth.data);
        require(actual_depth == double(depth), "normal7 changed source clear depth");
        c.token = private_scene_frame_int(*w, result, "scope_token");
        c.nonce = private_scene_frame_int(*w, result, "request_nonce");
        c.scope_matches = private_scene_frame_bool(*w, result, "scope_matches");
        require(c.token == token, "normal7 changed command token");
        c.prefix.binding_acquired = private_scene_frame_bool(*w, result, "binding_acquired");
        require(!c.prefix.binding_acquired || (c.scope_matches && c.nonce > 0), "normal7 binding has no matched scope");

        c.prefix.binding_known = 1;
        c.prefix.color_clear_called = private_scene_frame_bool(*w, result, "color_clear_called");
        c.prefix.color_clear_result = private_scene_frame_bool(*w, result, "color_clear_result");
        require((!c.prefix.color_clear_called || c.prefix.binding_acquired) &&
                (!c.prefix.color_clear_result || c.prefix.color_clear_called), "impossible normal7 color prefix");
        c.prefix.color_known = 1;
        out->depth_stencil_called = private_scene_frame_bool(*w, result, "depth_stencil_clear_called");
        out->depth_stencil_result = private_scene_frame_bool(*w, result, "depth_stencil_clear_result");
        out->attachments_observed = private_scene_frame_bool(*w, result, "attachments_observed");
        out->generation = private_scene_frame_int(*w, result, "attachment_generation");
        out->clear_serial = private_scene_frame_int(*w, result, "attachment_clear_serial");
        out->initialized_aspects = private_scene_frame_int(*w, result, "initialized_aspects");
        c.command_finished = private_scene_frame_bool(*w, result, "scope_command_finished");
        c.completed = private_scene_frame_bool(*w, result, "completed");
        c.known = private_scene_frame_bool(*w, result, "known");
        require(!c.completed || (c.known && c.prefix.color_clear_result && out->depth_stencil_called &&
                out->depth_stencil_result && out->attachments_observed && out->generation > 0 &&
                out->clear_serial > 0 && out->initialized_aspects == 6 && c.command_finished),
                "inconsistent normal7 eager-clear completion");
        source_frame_error(*w, result);
        if (!c.completed) return;
        out->window = window_id; out->group = group;
        source_normal7_group(*w, group, window_id, out->image, out->render_target, out->frame);
        require(out->image == image, "normal7 changed the cleared image");
    });
}

extern "C" int x5_source_normal7_draw(x5_window *w, int64_t token, uint64_t group,
        const x5_source_draw_operation_v1 *operations, size_t operation_count,
        const x5_source_draw_instance_v1 *instances, size_t instance_count,
        x5_source_normal7_draw_v1 *out, x5_win_error *error) {
    if (out) *out = {};
    return attempt(error, [&] {
        require(w && out && token > 0 && group, "invalid scoped normal7 draw");
        x5_window::Value window(*w), nt(*w), ng(*w), list(*w), result(*w);
        private_image_window(*w, window);
        const uint64_t window_id = private_scene_rid_id(*w, window);
        mesh_int(*w, nt, token); private_scene_rid(*w, ng, group);

        encode_source_draw_operations(w, operations, operation_count, instances, instance_count, list);
        const GDExtensionConstVariantPtr args[]{window.data, nt.data, ng.data, list.data};
        out->called = 1;
        w->run(w->service("RenderingServer"), "source_display_group_draw_normal_scoped", args, 4, result);
        require(private_image_group_field(*w, result, "requested_window_viewport") == window_id &&
                private_image_group_field(*w, result, "group") == group &&
                private_scene_frame_int(*w, result, "scope_token") == token, "normal7 draw changed its receiver");
        out->token = token; out->window = window_id; out->group = group;
        out->scope_matches = private_scene_frame_bool(*w, result, "scope_matches");
        out->command_finished = private_scene_frame_bool(*w, result, "scope_command_finished");
        out->operation_count = private_scene_frame_int(*w, result, "operation_count");
        out->operations_completed = private_scene_frame_int(*w, result, "operations_completed");
        require(out->operation_count == int64_t(operation_count) && out->operations_completed >= 0 &&
                out->operations_completed <= out->operation_count, "normal7 changed its ordered operation count");
        private_image_frame_value(*w, result, out->frame);
        x5_window::Value last(*w), version(*w);
        private_scene_frame_key(*w, result, "last_recording", last);
        if (source_frame_optional_key(*w, last, "version", version)) {
            source_frame_version(*w, last);
            require(private_scene_frame_bool(*w, last, "known") &&
                    private_scene_frame_bool(*w, last, "completed") &&
                    private_scene_frame_bool(*w, last, "scope_matches") &&
                    private_scene_frame_bool(*w, last, "scope_command_finished") &&
                    private_scene_frame_bool(*w, last, "attachments_observed") &&
                    private_image_group_field(*w, last, "requested_window_viewport") == window_id &&
                    private_image_group_field(*w, last, "group") == group &&
                    private_scene_frame_int(*w, last, "scope_token") == token, "normal7 retained or changed its last recording");
            out->nonce = private_scene_frame_int(*w, last, "request_nonce");
            out->generation = private_scene_frame_int(*w, last, "attachment_generation");
            out->clear_serial = private_scene_frame_int(*w, last, "attachment_clear_serial");
            out->initialized_aspects = private_scene_frame_int(*w, last, "initialized_aspects");
            out->last_recording = 1;
            source_frame_error(*w, last);
        }
        x5_private_scene_frame_v1 observed{};
        source_normal7_group(*w, group, window_id, out->image, out->render_target, observed);
        require(observed.epoch == out->frame.epoch && observed.engine_frame == out->frame.engine_frame &&
                observed.status == out->frame.status && observed.reason == out->frame.reason &&
                observed.raw_scene_clear_submitted == out->frame.raw_scene_clear_submitted &&
                observed.scene_path_completed == out->frame.scene_path_completed, "normal7 result changed before observation");
        out->known = 1;
        source_provenance_draw(*w, result, *out);
    });
}



extern "C" int x5_source_draw_material_rid_v1(x5_window *w, x5_unit_mesh *mesh,
        void *instance, void *material, uint64_t *out, x5_win_error *error) {
    if (out) *out = 0;
    return attempt(error, [&] {
        require(w && w->instance && mesh && &mesh->w == w && instance && material && out,
                "missing or foreign retained source material RID owner");
        bool owned = as_object(*w, mesh->material) == material;
        for (const auto &held : mesh->materials) owned |= as_object(*w, held->material) == material;
        require(owned, "source material RID does not belong to the retained mesh");
        x5_window::Value actual_mesh(*w), surface(*w), active(*w), rid(*w);
        w->run(instance, "get_mesh", nullptr, 0, actual_mesh);
        require(source_display_nullable_object(*w, actual_mesh) == as_object(*w, mesh->mesh),
                "source material RID instance changed its retained mesh");
        mesh_int(*w, surface, 0);
        const GDExtensionConstVariantPtr args[]{surface.data};
        w->run(instance, "get_active_material", args, 1, active);
        require(source_display_nullable_object(*w, active) == material,
                "source material RID differs from the effective surface material");
        w->run(material, "get_rid", nullptr, 0, rid);
        const uint64_t id = private_scene_rid_id(*w, rid);
        require(id != 0, "source material RID is empty");
        *out = id;
    });
}

extern "C" int x5_water_group_observation_begin(x5_window *w) {
    if (!w || w->water_observation.active) return 0;
    w->water_observation.active = true;
    return 1;
}
extern "C" void x5_water_group_observation_end(x5_window *w) {
    w->water_observation = {};
}

extern "C" int x5_world_output_begin(x5_window *w) {
    if (!w || w->world_output.active) return 0;
    w->world_output.active = true;
    return 1;
}
extern "C" void x5_world_output_end(x5_window *w) {
    w->world_output = {};
}
