#include "mouse_enter_context.h"
#include <cmath>

namespace {
void enter_context_call(x5_window &w, x5_window::Value &value, const char *method,
                        const GDExtensionConstVariantPtr *args, int count, x5_window::Value &out) {
    x5_window::Name name(w, method);
    GDExtensionCallError error{};
    w.call(value.data, name.data, args, count, out.data, &error);
    out.live = true;
    require(error.error == GDEXTENSION_CALL_OK, method);
}
void enter_context_field(x5_window &w, x5_window::Value &dictionary, const char *name, x5_window::Value &out) {
    x5_window::Value key(w);
    x5_scene_arg text{};
    text.kind = X5_SCENE_TEXT; text.text = name; text.length = std::strlen(name);
    arg(w, key, text);
    GDExtensionBool valid{};
    w.symbol<GDExtensionInterfaceVariantGetKeyed>("variant_get_keyed")(
        dictionary.data, key.data, out.data, &valid);
    out.live = true;
    require(valid, "mouse Enter context missing field");
}
}



extern "C" int x5_control_enter_context(x5_window *w, void *control, uint64_t expected,
                                      x5_mouse_enter_context *out, x5_win_error *failure) {
    return attempt(failure, [&] {
        require(w && control && expected && out, "invalid mouse Enter context arguments");
        x5_window::Value viewport(*w), context(*w), empty(*w);
        w->run(control, "get_viewport", nullptr, 0, viewport);
        w->run(as_object(*w, viewport), "get_x5_mouse_enter_context", nullptr, 0, context);
        require(w->type(context.data) == GDEXTENSION_VARIANT_TYPE_DICTIONARY,
                "mouse Enter context is not Dictionary");
        enter_context_call(*w, context, "is_empty", nullptr, 0, empty);
        require(w->type(empty.data) == GDEXTENSION_VARIANT_TYPE_BOOL,
                "invalid mouse Enter context presence");
        x5_mouse_enter_context result{};
        if (w->boolean(empty.data)) {
            *out = result;
            return;
        }

        x5_window::Value receiver(*w), point(*w), origin(*w);
        enter_context_field(*w, context, "receiver_id", receiver);
        enter_context_field(*w, context, "position", point);
        enter_context_field(*w, context, "origin", origin);
        result.receiver_id = uint64_t(int_result(*w, receiver));
        require(result.receiver_id == expected, "mouse Enter context belongs to another receiver");
        require(w->type(point.data) == GDEXTENSION_VARIANT_TYPE_VECTOR2,
                "mouse Enter context point is not Vector2");
        require(w->type(origin.data) == GDEXTENSION_VARIANT_TYPE_STRING,
                "mouse Enter context origin is not String");
        auto get = w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor");
        get(GDEXTENSION_VARIANT_TYPE_VECTOR2)(result.viewport, point.data);
        auto internal = w->symbol<GDExtensionInterfaceVariantGetPtrInternalGetter>(
            "variant_get_ptr_internal_getter")(GDEXTENSION_VARIANT_TYPE_STRING);
        require(internal, "mouse Enter origin String getter unavailable");
        auto utf8 = w->symbol<GDExtensionInterfaceStringToUtf8Chars>("string_to_utf8_chars");
        auto raw = internal(origin.data);
        const int64_t length = utf8(raw, nullptr, 0);
        char name[16]{};
        require(length >= 0 && length < int64_t(sizeof(name)), "mouse Enter origin exceeds bounded buffer");
        require(utf8(raw, name, length) == length, "mouse Enter origin changed during copy");
        if (std::strcmp(name, "hover") == 0) result.origin = 1;
        else if (std::strcmp(name, "hierarchy") == 0) result.origin = 2;
        else require(false, "unknown mouse Enter context origin");

        x5_window::Value identity(*w), transform(*w), inverse(*w), local(*w);
        w->run(control, "get_instance_id", nullptr, 0, identity);
        require(uint64_t(int_result(*w, identity)) == expected, "mouse Enter receiver identity changed");
        w->run(control, "get_global_transform_with_canvas", nullptr, 0, transform);
        require(w->type(transform.data) == GDEXTENSION_VARIANT_TYPE_TRANSFORM2D,
                "mouse Enter receiver transform is not Transform2D");
        enter_context_call(*w, transform, "affine_inverse", nullptr, 0, inverse);
        GDExtensionBool valid{};
        w->symbol<GDExtensionInterfaceVariantEvaluate>("variant_evaluate")(
            GDEXTENSION_VARIANT_OP_MULTIPLY, inverse.data, point.data, local.data, &valid);
        local.live = true;
        require(valid && w->type(local.data) == GDEXTENSION_VARIANT_TYPE_VECTOR2,
                "mouse Enter local transform failed");
        get(GDEXTENSION_VARIANT_TYPE_VECTOR2)(result.local, local.data);
        require(std::isfinite(result.local[0]) && std::isfinite(result.local[1]) &&
                std::isfinite(result.viewport[0]) && std::isfinite(result.viewport[1]),
                "mouse Enter point is outside finite native coordinates");
        result.available = 1;
        *out = result;
    });
}
