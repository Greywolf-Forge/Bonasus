#include "font_bound_witness.h"

extern "C" int x5_font_read_bound_glyph_row(x5_window *w, x5_font *face,
    uint32_t code, int pixels, int64_t index,
    x5_bound_font_glyph_row *out, x5_win_error *error) {
    return attempt(error, [&] {
        require(w && face && out && pixels > 0 && index >= -1,
                "invalid bound glyph observation");
        require(code <= 0x10ffff && !(code >= 0xd800 && code <= 0xdfff),
                "bound glyph observation needs a scalar");
        using Value = x5_window::Value;
        auto builtin = [&](Value &value, const char *method,
                           const GDExtensionConstVariantPtr *args, int count, Value &result) {
            x5_window::Name name(*w, method);
            GDExtensionCallError reply{};
            w->call(value.data, name.data, args, count, result.data, &reply);
            result.live = true;
            require(reply.error == GDEXTENSION_CALL_OK, method);
        };
        auto integer = [&](Value &value, int64_t n) {
            x5_scene_arg input{};
            input.kind = X5_SCENE_INT;
            input.number = n;
            arg(*w, value, input);
        };
        x5_bound_font_glyph_row result{};
        void *font = as_object(*w, face->object);
        Value identity(*w), rids(*w), count(*w);
        w->run(font, "get_instance_id", nullptr, 0, identity);
        result.font_id = static_cast<uint64_t>(int_result(*w, identity));
        require(result.font_id != 0, "bound glyph Font has no identity");
        w->run(font, "get_rids", nullptr, 0, rids);
        require(w->type(rids.data) == GDEXTENSION_VARIANT_TYPE_ARRAY, "bound Font RIDs not Array");
        builtin(rids, "size", nullptr, 0, count);
        result.count = int_result(*w, count);
        require(result.count >= 0 && (index == -1 || index < result.count),
                "bound Font RID index outside observed array");
        if (index == -1) {
            *out = result;
            return;
        }

        Value position(*w), rid(*w), rid_id(*w), primary(*w), character(*w), present(*w);
        integer(position, index);
        const GDExtensionConstVariantPtr at[]{position.data};
        builtin(rids, "get", at, 1, rid);
        require(w->type(rid.data) == GDEXTENSION_VARIANT_TYPE_RID, "bound Font member not RID");
        builtin(rid, "get_id", nullptr, 0, rid_id);
        result.rid = static_cast<uint64_t>(int_result(*w, rid_id));
        require(result.rid != 0, "bound Font has an invalid RID");
        w->run(w->service("TextServerManager"), "get_primary_interface", nullptr, 0, primary);
        void *server = as_object(*w, primary);
        integer(character, code);
        const GDExtensionConstVariantPtr has_args[]{rid.data, character.data};
        w->run(server, "font_has_char", has_args, 2, present);
        require(w->type(present.data) == GDEXTENSION_VARIANT_TYPE_BOOL, "bound RID presence not Bool");
        result.present = w->boolean(present.data) != 0;
        if (result.present) {
            Value size(*w), zero(*w), glyph(*w), advance(*w);
            integer(size, pixels);
            integer(zero, 0);
            const GDExtensionConstVariantPtr glyph_args[]{rid.data, size.data, character.data, zero.data};
            w->run(server, "font_get_glyph_index", glyph_args, 4, glyph);
            result.glyph = int_result(*w, glyph);
            const GDExtensionConstVariantPtr advance_args[]{rid.data, size.data, glyph.data};
            w->run(server, "font_get_glyph_advance", advance_args, 3, advance);
            require(w->type(advance.data) == GDEXTENSION_VARIANT_TYPE_VECTOR2, "bound RID advance not Vector2");
            auto convert = w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
                "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_VECTOR2);
            require(convert != nullptr, "bound RID Vector2 conversion absent");
            float xy[2]{};
            convert(xy, advance.data);
            result.advance_x = xy[0];
            result.advance_y = xy[1];
        }
        *out = result;
    });
}
