namespace {
void caret_key(x5_window &w, x5_window::Value &dictionary, const char *name, x5_window::Value &out) {
    x5_window::Value key(w);
    x5_scene_arg field{};
    field.kind = X5_SCENE_TEXT; field.text = name; field.length = std::strlen(name);
    arg(w, key, field);
    GDExtensionBool valid{};
    w.symbol<GDExtensionInterfaceVariantGetKeyed>("variant_get_keyed")(dictionary.data, key.data, out.data, &valid);
    out.live = true;
    require(valid, "caret snapshot missing field");
}
int64_t caret_integer(x5_window &w, x5_window::Value &d, const char *name) {
    x5_window::Value v(w); caret_key(w, d, name, v);
    return int_result(w, v);
}
bool caret_boolean(x5_window &w, x5_window::Value &d, const char *name) {
    x5_window::Value v(w); caret_key(w, d, name, v);
    require(w.type(v.data) == GDEXTENSION_VARIANT_TYPE_BOOL, "caret snapshot field is not bool");
    return w.boolean(v.data) != 0;
}
void caret_rect(x5_window &w, x5_window::Value &d, const char *name, float out[4]) {
    x5_window::Value v(w); caret_key(w, d, name, v);
    require(w.type(v.data) == GDEXTENSION_VARIANT_TYPE_RECT2, "caret snapshot field is not Rect2");
    w.symbol<GDExtensionInterfaceGetVariantToTypeConstructor>("get_variant_to_type_constructor")(
        GDEXTENSION_VARIANT_TYPE_RECT2)(out, v.data);
}
void caret_reason(x5_window &w, x5_window::Value &d, char out[64]) {
    x5_window::Value v(w); caret_key(w, d, "reason", v);
    require(w.type(v.data) == GDEXTENSION_VARIANT_TYPE_STRING, "caret snapshot reason is not String");
    auto get = w.symbol<GDExtensionInterfaceVariantGetPtrInternalGetter>("variant_get_ptr_internal_getter")(GDEXTENSION_VARIANT_TYPE_STRING);
    require(get, "caret reason String getter unavailable");
    auto utf8 = w.symbol<GDExtensionInterfaceStringToUtf8Chars>("string_to_utf8_chars");
    auto text = get(v.data);
    const int64_t n = utf8(text, nullptr, 0);
    require(n >= 0 && n < 64, "caret snapshot reason exceeds bounded buffer");
    require(utf8(text, out, n) == n, "caret reason changed during readback");
    out[n] = '\0';
}
}

extern "C" int x5_edit_caret_bind(x5_window *w, void *edit, x5_texture *texture,
        const int32_t region[4], const int32_t margins[4], const float rgba[4],
        const int32_t size[2], const int32_t offset[2], const int32_t extent[4],
        uint64_t *skin_id, x5_win_error *failure) {
    return attempt(failure, [&] {
        require(w && edit && region && margins && rgba && size && offset && extent && skin_id,
                "invalid caret resource arguments");
        x5_window::Value style(*w), canvas(*w);
        instantiate_resource(*w, texture ? "StyleBoxTexture" : "StyleBoxEmpty", style);
        void *node = as_object(*w, style);
        if (texture) {
            instantiate_resource(*w, "CanvasTexture", canvas);
            x5_window::Value diffuse(*w), filter(*w), filtered(*w), attached(*w);
            const GDExtensionConstVariantPtr image[]{texture->object.data};
            w->run(as_object(*w, canvas), "set_diffuse_texture", image, 1, diffuse);
            int64_t nearest = 1; w->integer(filter.data, &nearest); filter.live = true;
            const GDExtensionConstVariantPtr filtering[]{filter.data};
            w->run(as_object(*w, canvas), "set_texture_filter", filtering, 1, filtered);
            const GDExtensionConstVariantPtr wrapped[]{canvas.data};
            w->run(node, "set_texture", wrapped, 1, attached);
            x5_window::Value rect(*w), placed(*w), color(*w), tinted(*w);
            float box[]{float(region[0]), float(region[1]), float(region[2]), float(region[3])};
            w->symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>("get_variant_from_type_constructor")(
                GDEXTENSION_VARIANT_TYPE_RECT2)(rect.data, box); rect.live = true;
            const GDExtensionConstVariantPtr area[]{rect.data};
            w->run(node, "set_region_rect", area, 1, placed);
            w->color(color.data, const_cast<float *>(rgba)); color.live = true;
            const GDExtensionConstVariantPtr modulation[]{color.data};
            w->run(node, "set_modulate", modulation, 1, tinted);
            for (int i = 0; i < 4; ++i) {
                x5_window::Value side(*w), margin(*w), result(*w);
                x5_scene_arg a{}, b{};
                a.kind = X5_SCENE_INT; a.number = i;
                b.kind = X5_SCENE_REAL; b.real = margins[i];
                arg(*w, side, a); arg(*w, margin, b);
                const GDExtensionConstVariantPtr args[]{side.data, margin.data};
                w->run(node, "set_texture_margin", args, 2, result);
            }
            for (const char *method : {"set_h_axis_stretch_mode", "set_v_axis_stretch_mode"}) {
                x5_window::Value mode(*w), result(*w);
                int64_t tile = 1; w->integer(mode.data, &tile); mode.live = true;
                const GDExtensionConstVariantPtr args[]{mode.data};
                w->run(node, method, args, 1, result);
            }
        }
        x5_window::Value size_value(*w), offset_value(*w), extent_value(*w), accepted(*w), id(*w);
        auto from = w->symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>("get_variant_from_type_constructor");
        int32_t size_copy[]{size[0], size[1]}, offset_copy[]{offset[0], offset[1]};
        int32_t extent_copy[]{extent[0], extent[1], extent[2], extent[3]};
        from(GDEXTENSION_VARIANT_TYPE_VECTOR2I)(size_value.data, size_copy); size_value.live = true;
        from(GDEXTENSION_VARIANT_TYPE_VECTOR2I)(offset_value.data, offset_copy); offset_value.live = true;
        from(GDEXTENSION_VARIANT_TYPE_VECTOR4I)(extent_value.data, extent_copy); extent_value.live = true;
        const GDExtensionConstVariantPtr args[]{style.data, size_value.data, offset_value.data, extent_value.data};
        w->run(edit, "set_x5_insert_caret_skin", args, 4, accepted);
        require(w->type(accepted.data) == GDEXTENSION_VARIANT_TYPE_BOOL && w->boolean(accepted.data),
                "native caret skin refused; previous resource retained");
        w->run(node, "get_instance_id", nullptr, 0, id);
        *skin_id = uint64_t(int_result(*w, id));
    });
}

extern "C" int x5_edit_caret_read(x5_window *w, void *edit, x5_edit_caret_snapshot *out, x5_win_error *failure) {
    return attempt(failure, [&] {
        require(w && edit && out, "invalid caret snapshot arguments");
        x5_window::Value d(*w);
        w->run(edit, "get_x5_insert_caret_snapshot", nullptr, 0, d);
        require(w->type(d.data) == GDEXTENSION_VARIANT_TYPE_DICTIONARY, "caret snapshot is not Dictionary");
        require(caret_integer(*w, d, "contract") == 1 && caret_boolean(*w, d, "last_draw"),
                "unsupported caret snapshot contract");
        x5_edit_caret_snapshot result{};
        result.serial = caret_integer(*w, d, "serial");
        result.skin_revision = caret_integer(*w, d, "skin_revision");
        result.current_skin_revision = caret_integer(*w, d, "current_skin_revision");
        result.skin_id = uint64_t(caret_integer(*w, d, "skin_id"));
        result.current_skin_id = uint64_t(caret_integer(*w, d, "current_skin_id"));
        result.scalar_index = caret_integer(*w, d, "scalar_index");
        result.available = caret_boolean(*w, d, "available");
        result.eligible = caret_boolean(*w, d, "eligible");
        result.has_rect = caret_boolean(*w, d, "has_rect");
        result.skin_draw_called = caret_boolean(*w, d, "skin_draw_called");
        result.phase_on = caret_boolean(*w, d, "phase_on");
        result.caret_allowed = caret_boolean(*w, d, "caret_allowed");
        result.drag_force = caret_boolean(*w, d, "drag_force");
        result.using_placeholder = caret_boolean(*w, d, "using_placeholder");
        caret_rect(*w, d, "native_rect", result.native_rect);
        caret_rect(*w, d, "skin_rect", result.skin_rect);
        caret_reason(*w, d, result.reason);
        *out = result;
    });
}
