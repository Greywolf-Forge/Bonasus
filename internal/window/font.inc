#include "font.h"
#include <ft2build.h>
#include FT_FREETYPE_H
#include FT_MULTIPLE_MASTERS_H

struct x5_font {
    x5_window::Value object;
    explicit x5_font(x5_window &w) : object(w) {}
};

namespace {
void packed(x5_window &, GDExtensionVariantType, size_t, x5_window::Value &);

void *font_symbol(x5_window &w, const char *name) {
    auto ptr = library_symbol(w.library, name);
    require(ptr, name);
    return ptr;
}



void named_font_instance(x5_window &w, void *obj, x5_window::Value &cache,
                         const uint8_t *raw, size_t count, int selected) {
#define X5_FT(name) auto name = reinterpret_cast<decltype(&::FT_##name)>(font_symbol(w, "FT_" #name))
    X5_FT(Init_FreeType); X5_FT(Done_FreeType); X5_FT(New_Memory_Face); X5_FT(Done_Face);
    X5_FT(Get_MM_Var); X5_FT(Done_MM_Var); X5_FT(Get_Var_Design_Coordinates);
#undef X5_FT
    FT_Library lib{};
    require(Init_FreeType(&lib) == 0, "FreeType initialization failed");
    std::unique_ptr<FT_LibraryRec_, decltype(Done_FreeType)> owner(lib, Done_FreeType);
    FT_Face face{};
    require(count <= LONG_MAX && New_Memory_Face(lib, raw, FT_Long(count), selected, &face) == 0,
            "cannot open named font instance");
    std::unique_ptr<FT_FaceRec_, decltype(Done_Face)> instance(face, Done_Face);
    require(FT_IS_NAMED_INSTANCE(face) && face->face_index == selected, "unavailable named font instance");
    FT_MM_Var *mm{};
    require(Get_MM_Var(face, &mm) == 0, "cannot read variable font axes");
    auto release = [=](FT_MM_Var *info) { Done_MM_Var(lib, info); };
    std::unique_ptr<FT_MM_Var, decltype(release)> axes(mm, release);
    require(mm->num_axis && mm->axis, "missing variable font axes");
    std::vector<FT_Fixed> coords(mm->num_axis);
    require(Get_Var_Design_Coordinates(face, mm->num_axis, coords.data()) == 0,
            "cannot read named font coordinates");
    x5_window::Value dict(w), ignored(w);
    packed(w, GDEXTENSION_VARIANT_TYPE_DICTIONARY, 0, dict);
    auto set = w.symbol<GDExtensionInterfaceVariantSetKeyed>("variant_set_keyed");
    for (FT_UInt j = 0; j < mm->num_axis; ++j) {
        const auto &axis = mm->axis[j];
        require(coords[j] >= axis.minimum && coords[j] <= axis.maximum, "font axis out of range");
        x5_window::Value key(w), value(w);
        int64_t tag = axis.tag;
        w.integer(key.data, &tag);
        key.live = true;
        x5_scene_arg v{};
        v.kind = X5_SCENE_REAL;
        v.real = double(coords[j]) / 65536.0;
        arg(w, value, v);
        GDExtensionBool valid{};
        set(dict.data, key.data, value.data, &valid);
        require(valid, "font axis rejected");
    }
    const GDExtensionConstVariantPtr args[]{cache.data, dict.data};
    w.run(obj, "set_variation_coordinates", args, 2, ignored);
}

void face_string(x5_window &w, x5_window::Value &v, const char *name) {
    x5_scene_arg a{};
    a.kind = X5_SCENE_TEXT;
    a.text = name;
    a.length = std::strlen(name);
    arg(w, v, a);
}
bool face_matches(x5_window &w, void *obj, const char *method, const char *wanted) {
    x5_window::Value actual(w), family(w), comparison(w);
    w.run(obj, method, nullptr, 0, actual);
    require(w.type(actual.data) == GDEXTENSION_VARIANT_TYPE_STRING, "invalid font name");
    face_string(w, family, wanted);
    const GDExtensionConstVariantPtr args[]{family.data};
    x5_window::Name cmp(w, "nocasecmp_to");
    GDExtensionCallError error{};
    w.call(actual.data, cmp.data, args, 1, comparison.data, &error);
    comparison.live = true;
    require(error.error == GDEXTENSION_CALL_OK, "cannot compare font names");
    return int_result(w, comparison) == 0;
}
}

extern "C" int x5_font_file(x5_window *w, const uint8_t *raw, size_t count, const char *family,
                            const char *style, int selected, x5_font **out, int *face_index, x5_win_error *error) {
    return attempt(error, [&] {
        auto candidate = std::make_unique<x5_font>(*w);
        instantiate_resource(*w, "FontFile", candidate->object);
        auto *obj = as_object(*w, candidate->object);
        x5_window::Value bytes(*w), ignored(*w);
        copy_packed(*w, raw, count, bytes);
        const GDExtensionConstVariantPtr args[]{bytes.data};
        w->run(obj, "set_data", args, 1, ignored);
        x5_window::Value faces(*w);
        w->run(obj, "get_face_count", nullptr, 0, faces);
        const auto total = int_result(*w, faces);
        const auto first = selected < 0 ? 0 : (selected & 0xffff);
        const auto end = selected < 0 ? total : int64_t(first) + 1;
        require(selected >= -1 && end <= total && end <= 0x7fff, "font collection face is unavailable");
        for (int64_t i = first; i < end; i++) {
            x5_window::Value cache(*w), index(*w), ignored_index(*w);
            int64_t zero = 0;
            w->integer(cache.data, &zero);
            cache.live = true;
            w->integer(index.data, &i);
            index.live = true;
            const GDExtensionConstVariantPtr face[]{cache.data, index.data};
            w->run(obj, "set_face_index", face, 2, ignored_index);
            if (selected > 0xffff) named_font_instance(*w, obj, cache, raw, count, selected);
            if (selected >= 0 || (face_matches(*w, obj, "get_font_name", family) &&
                                  face_matches(*w, obj, "get_font_style_name", style))) {
                *face_index = static_cast<int>(i);
                *out = candidate.release();
                break;
            }
        }
    });
}


static constexpr float caption_slant = 0.25f;
extern "C" x5_font *x5_font_variation(x5_window *w, x5_font *base, int flags, x5_win_error *fail) {
    std::unique_ptr<x5_font> result;
    const bool ok = attempt(fail, [&] {
        require(base && flags && !(flags & ~(X5_FONT_EMBOLDEN | X5_FONT_OBLIQUE)), "invalid caption font variation");
        result = std::make_unique<x5_font>(*w);
        instantiate_resource(*w, "FontVariation", result->object);
        auto *obj = as_object(*w, result->object);
        x5_window::Value ignored(*w);
        const GDExtensionConstVariantPtr font[]{base->object.data};
        w->run(obj, "set_base_font", font, 1, ignored);
        if (flags & X5_FONT_EMBOLDEN) {
            x5_window::Value strength(*w), ret(*w);
            x5_scene_arg amount{};
            amount.kind = X5_SCENE_REAL;
            amount.real = 1.2;
            arg(*w, strength, amount);
            const GDExtensionConstVariantPtr factor[]{strength.data};
            w->run(obj, "set_variation_embolden", factor, 1, ret);
        }
        if (flags & X5_FONT_OBLIQUE) {
            x5_window::Value transform(*w), ret(*w);
            auto make = w->symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>(
                "get_variant_from_type_constructor")(GDEXTENSION_VARIANT_TYPE_TRANSFORM2D);
            require(make, "caption font transform unavailable");

            float shear[]{1, 0, -caption_slant, 1, 0, 0};
            make(transform.data, shear);
            transform.live = true;
            const GDExtensionConstVariantPtr arg[]{transform.data};
            w->run(obj, "set_variation_transform", arg, 1, ret);
        }
    });
    return ok ? result.release() : nullptr;
}


extern "C" int x5_font_line_metrics(x5_window *w, x5_font *face, int pixels,
                                    int ascent, int descent, x5_win_error *error) {
    return attempt(error, [&] {
        using Value = x5_window::Value;
        require(face && pixels > 0 && ascent >= 0 && descent >= 0, "invalid font line metrics");
        void *font = as_object(*w, face->object);
        Value rids(*w), rid(*w), primary(*w), size(*w);
        w->run(font, "get_rids", nullptr, 0, rids);
        x5_window::Name front(*w, "front");
        GDExtensionCallError reply{};
        w->call(rids.data, front.data, nullptr, 0, rid.data, &reply);
        rid.live = true;
        require(reply.error == GDEXTENSION_CALL_OK && w->type(rid.data) == GDEXTENSION_VARIANT_TYPE_RID,
                "missing private GFont RID");
        w->run(w->service("TextServerManager"), "get_primary_interface", nullptr, 0, primary);
        void *server = as_object(*w, primary);
        x5_scene_arg n{};
        n.kind = X5_SCENE_INT;
        n.number = pixels;
        arg(*w, size, n);
        auto read = w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_FLOAT);
        auto metric = [&](const char *setter, const char *getter, int requested) {
            Value value(*w), done(*w), actual(*w);
            x5_scene_arg f{};
            f.kind = X5_SCENE_REAL;
            f.real = requested;
            arg(*w, value, f);
            const GDExtensionConstVariantPtr args[]{rid.data, size.data, value.data};
            w->run(server, setter, args, 3, done);
            const GDExtensionConstVariantPtr request[]{size.data};
            w->run(font, getter, request, 1, actual);
            require(w->type(actual.data) == GDEXTENSION_VARIANT_TYPE_FLOAT, getter);
            double found{};
            read(&found, actual.data);
            require(std::abs(found - requested) < 0.001, "GFont line metric readback differs");
        };
        metric("font_set_ascent", "get_ascent", ascent);
        metric("font_set_descent", "get_descent", descent);
    });
}


extern "C" int x5_font_read_char_metric(x5_window *w, x5_font *face, uint32_t code,
                                         int pixels, x5_font_char_metric *out,
                                         x5_win_error *error) {
    return attempt(error, [&] {
        require(w && face && out && pixels > 0, "invalid bound Font metric request");
        require(code <= 0x10ffff && !(code >= 0xd800 && code <= 0xdfff),
                "bound Font metric needs a Unicode scalar");
        void *font = as_object(*w, face->object);
        x5_font_char_metric result{};
        x5_window::Value identity(*w), character(*w), present(*w);
        w->run(font, "get_instance_id", nullptr, 0, identity);
        result.font_id = static_cast<uint64_t>(int_result(*w, identity));
        require(result.font_id != 0, "bound Font has no native identity");

        x5_scene_arg unit{};
        unit.kind = X5_SCENE_INT;
        unit.number = code;
        arg(*w, character, unit);
        const GDExtensionConstVariantPtr query[]{character.data};
        w->run(font, "has_char", query, 1, present);
        require(w->type(present.data) == GDEXTENSION_VARIANT_TYPE_BOOL,
                "bound Font has_char did not return Bool");
        result.present = w->boolean(present.data) != 0;
        if (result.present) {
            x5_window::Value size(*w), extent(*w);
            x5_scene_arg px{};
            px.kind = X5_SCENE_INT;
            px.number = pixels;
            arg(*w, size, px);
            const GDExtensionConstVariantPtr args[]{character.data, size.data};
            w->run(font, "get_char_size", args, 2, extent);
            require(w->type(extent.data) == GDEXTENSION_VARIANT_TYPE_VECTOR2,
                    "bound Font get_char_size did not return Vector2");
            auto convert = w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
                "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_VECTOR2);
            require(convert != nullptr, "missing bound Font Vector2 conversion");
            float xy[2]{};
            convert(xy, extent.data);
            result.width = xy[0];
            result.height = xy[1];
        }
        *out = result;
    });
}
extern "C" void *x5_font_ref(x5_window *w, x5_font *font) { return as_object(*w, font->object); }
extern "C" void x5_font_drop(x5_font *font) { delete font; }

#include "game_font.inc"

#include "font_advances.inc"

#include "font_outline.inc"
