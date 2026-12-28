extern "C" x5_font *x5_bitmap_font(x5_window *w, x5_font *primary, x5_bitmap_role role,
                                 int px, int ascent_px, int descent_px,
                                 const x5_bitmap_page *pages, size_t n_pages,
                                 const x5_font_cell *cells, size_t count, uint64_t *id,
                                 x5_win_error *failure) {
    std::unique_ptr<x5_font> bank;
    const bool ok = attempt(failure, [&] {
        require(primary && pages && n_pages && px > 0 && cells && count && ascent_px > 0 &&
                    descent_px >= 0,
                "incomplete bitmap font");
        using Value = x5_window::Value;
        auto make = w->symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>(
            "get_variant_from_type_constructor");
        auto integer = [&](Value &v, int64_t n) {
            w->integer(v.data, &n);
            v.live = true;
        };
        auto native = [&](Value &v, GDExtensionVariantType t, void *p) {
            make(t)(v.data, p);
            v.live = true;
        };
        auto call = [&](void *target, const char *method,
                        std::initializer_list<GDExtensionConstVariantPtr> args) {
            Value ignored(*w);
            w->run(target, method, args.begin(), args.size(), ignored);
        };
        Value size(*w), pair(*w), zero(*w), no(*w);
        integer(size, px);
        integer(zero, 0);
        int32_t cache[]{px, 0};
        native(pair, GDEXTENSION_VARIANT_TYPE_VECTOR2I, cache);
        GDExtensionBool disabled = 0;
        native(no, GDEXTENSION_VARIANT_TYPE_BOOL, &disabled);
        bank = std::make_unique<x5_font>(*w);
        instantiate_resource(*w, "FontFile", bank->object);
        void *bitmap = as_object(*w, bank->object);
        void *regular = as_object(*w, primary->object);
        call(bitmap, "set_fixed_size", {size.data});
        call(bitmap, "set_fixed_size_scale_mode", {zero.data});



        if (role == X5_GAME_SYMBOLS) call(bitmap, "set_allow_system_fallback", {no.data});
        call(bitmap, "set_generate_mipmaps", {no.data});
        Value ascent(*w), descent(*w);
        double a = ascent_px, d = descent_px;
        native(ascent, GDEXTENSION_VARIANT_TYPE_FLOAT, &a);
        native(descent, GDEXTENSION_VARIANT_TYPE_FLOAT, &d);
        call(bitmap, "set_cache_ascent", {zero.data, size.data, ascent.data});
        call(bitmap, "set_cache_descent", {zero.data, size.data, descent.data});
        for (size_t p = 0; p < n_pages; ++p) {
            const auto &page = pages[p];
            require(page.width > 0 && page.height > 0 && page.pixels, "invalid bitmap font page");
            Value image(*w), data(*w), iw(*w), ih(*w), rgba(*w), page_index(*w);
            instantiate_resource(*w, "Image", image);
            integer(iw, page.width);
            integer(ih, page.height);
            integer(rgba, 5);
            integer(page_index, p);
            copy_packed(*w, page.pixels, size_t(page.width) * size_t(page.height) * 4, data);
            call(as_object(*w, image), "set_data", {iw.data, ih.data, no.data, rgba.data, data.data});
            call(bitmap, "set_texture_image", {zero.data, pair.data, page_index.data, image.data});
        }
        for (size_t i = 0; i < count; i++) {
            const auto &cell = cells[i];
            Value code(*w), advance(*w), offset(*w), extent(*w), uv(*w), texture(*w);
            integer(code, cell.code);
            integer(texture, cell.page);
            float step[]{float(cell.advance), 0}, origin[]{cell.left, cell.top};
            float dimensions[]{float(cell.width), float(cell.height)};
            float region[]{float(cell.x), float(cell.y), dimensions[0], dimensions[1]};
            native(advance, GDEXTENSION_VARIANT_TYPE_VECTOR2, step);
            native(offset, GDEXTENSION_VARIANT_TYPE_VECTOR2, origin);
            native(extent, GDEXTENSION_VARIANT_TYPE_VECTOR2, dimensions);
            native(uv, GDEXTENSION_VARIANT_TYPE_RECT2, region);
            call(bitmap, "set_glyph_advance", {zero.data, size.data, code.data, advance.data});
            call(bitmap, "set_glyph_offset", {zero.data, pair.data, code.data, offset.data});
            call(bitmap, "set_glyph_size", {zero.data, pair.data, code.data, extent.data});
            call(bitmap, "set_glyph_uv_rect", {zero.data, pair.data, code.data, uv.data});
            call(bitmap, "set_glyph_texture_idx", {zero.data, pair.data, code.data, texture.data});
            const GDExtensionConstVariantPtr glyph[]{code.data};
            Value actual(*w);
            w->run(bitmap, "has_char", glyph, 1, actual);
            require(w->boolean(actual.data), "bitmap font lost the assigned glyph");
        }



        Value fallbacks(*w), appended(*w), retained(*w);
        w->run(bitmap, "get_fallbacks", nullptr, 0, fallbacks);
        x5_window::Name append(*w, "append");
        GDExtensionCallError e{};
        const GDExtensionConstVariantPtr plain[]{primary->object.data};
        w->call(fallbacks.data, append.data, plain, 1, appended.data, &e);
        appended.live = true;
        require(e.error == GDEXTENSION_CALL_OK, "bitmap fallback append failed");
        call(bitmap, "set_fallbacks", {fallbacks.data});
        w->run(bitmap, "get_fallbacks", nullptr, 0, retained);
        x5_window::Name front(*w, "front");
        Value actual(*w);
        w->call(retained.data, front.data, nullptr, 0, actual.data, &e);
        actual.live = true;
        require(e.error == GDEXTENSION_CALL_OK && as_object(*w, actual) == regular,
                "bitmap font lost the caption face");
        if (!id) return;
        Value identity(*w), path(*w);
        w->run(bitmap, "get_instance_id", nullptr, 0, identity);
        *id = static_cast<uint64_t>(int_result(*w, identity));
        const std::string name = "res://bonasusx5-gamefont-" + std::to_string(*id) + ".tres";
        face_string(*w, path, name.c_str());
        call(bitmap, "take_over_path", {path.data});
    });
    return ok ? bank.release() : nullptr;
}
