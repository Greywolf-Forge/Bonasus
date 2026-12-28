#include "pointer.h"
namespace {
struct PointerBinding {
    x5_window *w;
    uintptr_t token;
    void *control;
    bool keys;
    uint64_t minimap{};
    int edit_keys{};
    bool motion{};
    bool local_motion{};
};
void *hovered_control(x5_window &w, void *node);
void pointer_call(void *data, const GDExtensionConstVariantPtr *args,
                  GDExtensionInt n, GDExtensionVariantPtr,
                  GDExtensionCallError *error) noexcept {
    auto &binding = *static_cast<PointerBinding *>(data);
    auto &w = *binding.w;
    error->error = GDEXTENSION_CALL_ERROR_INVALID_ARGUMENT;
    try {
        require(n == 1 && w.type(args[0]) == GDEXTENSION_VARIANT_TYPE_OBJECT,
                "expected input event");
        auto get = w.symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor");
        void *event = nullptr;
        get(GDEXTENSION_VARIANT_TYPE_OBJECT)(&event,
                                             const_cast<void *>(args[0]));
        require(event, "missing input event");
        auto is = [&](const char *cls) {
            x5_window::Value name(w), match(w);
            x5_scene_arg a{};
            a.kind = X5_SCENE_TEXT;
            a.text = cls;
            a.length = std::strlen(cls);
            arg(w, name, a);
            const GDExtensionConstVariantPtr test[]{name.data};
            w.run(event, "is_class", test, 1, match);
            return w.boolean(match.data) != 0;
        };
        auto bit = [&](const char *method) {
            x5_window::Value v(w);
            w.run(event, method, nullptr, 0, v);
            require(w.type(v.data) == GDEXTENSION_VARIANT_TYPE_BOOL,
                    "invalid input modifier");
            return w.boolean(v.data) != 0;
        };
        auto pos = [&](void *obj, const char *method, float (&p)[2]) {
            x5_window::Value xy(w);
            w.run(obj, method, nullptr, 0, xy);
            require(w.type(xy.data) == GDEXTENSION_VARIANT_TYPE_VECTOR2,
                    "invalid client input point");
            get(GDEXTENSION_VARIANT_TYPE_VECTOR2)(p, xy.data);
        };
        if (binding.motion && w.flight_mouse_owner && is("InputEventMouseMotion")) {
            float delta[2];
            pos(event, "get_relative", delta);
            w.flight_motion[0] += delta[0];
            w.flight_motion[1] += delta[1];
        } else if (binding.local_motion && is("InputEventMouseMotion")) {
            float p[2];pos(event,"get_position",p);
            x5_window::Value buttons(w);w.run(event,"get_button_mask",nullptr,0,buttons);
            x5_go_pointer_motion(binding.token,p[0],p[1],0,1,static_cast<uint32_t>(int_result(w,buttons)));
        } else if (binding.motion) {
            if (is("InputEventMouseMotion")) {
                float p[2];
                pos(event, "get_position", p);


                void *hover = hovered_control(w, binding.control);
                x5_window::Value buttons(w);
                w.run(event, "get_button_mask", nullptr, 0, buttons);
                x5_go_pointer_motion(binding.token, p[0], p[1],
                                     hover == binding.control,
                                     hover && hover != binding.control,
                                     static_cast<uint32_t>(int_result(w, buttons)));
            }
        } else if (binding.edit_keys) {
            if (is("InputEventKey") && bit("is_pressed") && !bit("is_echo") &&
                !bit("is_alt_pressed") && !bit("is_ctrl_pressed") &&
                !bit("is_meta_pressed") && !bit("is_canceled")) {
                x5_window::Value key(w);
                w.run(event, "get_keycode", nullptr, 0, key);
                constexpr int special = 1 << 22;
                const auto code = int_result(w, key);
                const bool shift = bit("is_shift_pressed");
                int local = 0, mask = 0;
                if (code == (special | 2) || code == (special | 3)) {
                    local = shift || code == (special | 3) ? -9 : 9;
                    mask = 4;
                } else if (!shift && code == (special | 5)) {
                    local = 13;
                    mask = 1;
                } else if (!shift && code == (special | 1)) {
                    local = 27;
                    mask = 2;
                }
                if ((binding.edit_keys & mask) && x5_go_edit_key(binding.token, local)) {
                    x5_window::Value accepted(w);
                    w.run(binding.control, "accept_event", nullptr, 0, accepted);
                }
            }
        } else if (binding.minimap) {
            const bool drag=is("InputEventMouseMotion");
            bool deliver=false;
            if (drag || is("InputEventMouseButton")) {
                x5_window::Value value(w);
                w.run(event, drag ? "get_button_mask" : "get_button_index", nullptr, 0, value);
                auto button=int_result(w,value);
                deliver=drag ? (button&1)!=0 : button==1 && bit("is_pressed");
            }
            if (deliver) {
                float xy[2]; pos(event,"get_position",xy);
                x5_go_minimap_pointer(binding.token,binding.minimap,xy[0],xy[1],drag);
            }
        } else if (!binding.keys && is("InputEventMouseButton")) {
            float p[2];
            pos(event, "get_position", p);
            x5_window::Value button(w);
            w.run(event, "get_button_index", nullptr, 0, button);
            x5_go_pointer_event(binding.token, int_result(w, button), p[0],
                                p[1], bit("is_pressed"), bit("is_alt_pressed"),
                                bit("is_shift_pressed"),
                                bit("is_ctrl_pressed"), bit("is_double_click"));
        } else if (binding.keys && is("InputEventKey")) {
            float p[2];
            pos(binding.control, "get_local_mouse_position", p);
            x5_window::Value key(w), location(w);
            w.run(event, "get_physical_keycode", nullptr, 0, key);
            w.run(event, "get_location", nullptr, 0, location);
            x5_go_key_event(binding.token, int_result(w, key),
                            int_result(w, location), p[0], p[1],
                            bit("is_pressed"), bit("is_alt_pressed"),
                            bit("is_shift_pressed"), bit("is_ctrl_pressed"));
        }
        error->error = GDEXTENSION_CALL_OK;
    } catch (...) {
    }
}
void attach_input_script(x5_window *w, void *obj, const char *relay) {
    x5_window::Value script(*w), source(*w), written(*w), compiled(*w), attached(*w);
    instantiate_resource(*w, "GDScript", script);
    x5_scene_arg text{};
    text.kind = X5_SCENE_TEXT;
    text.text = relay;
    text.length = std::strlen(relay);
    arg(*w, source, text);
    const GDExtensionConstVariantPtr code[]{source.data};
    auto *resource = as_object(*w, script);
    w->run(resource, "set_source_code", code, 1, written);
    w->run(resource, "reload", nullptr, 0, compiled);
    require(int_result(*w, compiled) == 0, "failed to compile native input relay");
    const GDExtensionConstVariantPtr value[]{script.data};
    w->run(obj, "set_script", value, 1, attached);
}
}
extern "C" int x5_control_pointer(x5_window *w, void *obj, uintptr_t token,
                                  const char *relay, int motion, x5_win_error *e) {
    return attempt(e, [&] {
        require(!motion || relay != nullptr, "motion input requires its script relay");
        connect_signal(*w, obj, "gui_input", PointerBinding{w, token, obj, false}, pointer_call);
        if (!relay) return;
        attach_input_script(w, obj, relay);
        connect_signal(*w, obj, "world_key", PointerBinding{w, token, obj, true}, pointer_call);
        if (motion) connect_signal(*w, obj, "world_motion", PointerBinding{w, token, obj, false, 0, false, true}, pointer_call);
    });
}

extern "C" int x5_edit_keys_listen(x5_window *w, void *obj, uintptr_t token, int keys, x5_win_error *error) {
    return attempt(error, [&] {
        connect_signal(*w, obj, "gui_input", PointerBinding{w, token, obj, false, 0, keys}, pointer_call);
    });
}

extern "C" int x5_minimap_pointer(x5_window *w,void *obj,uintptr_t token,uint64_t handle,x5_win_error *e) {
    return attempt(e,[&]{connect_signal(*w,obj,"gui_input",PointerBinding{w,token,obj,false,handle},pointer_call);});
}

namespace {
void *hovered_control(x5_window &w, void *node) {
    x5_window::Value viewport(w), hover(w);
    w.run(node, "get_viewport", nullptr, 0, viewport);
    w.run(as_object(w, viewport), "gui_get_hovered_control", nullptr, 0, hover);
    if (w.type(hover.data) != GDEXTENSION_VARIANT_TYPE_OBJECT) return nullptr;
    void *object = nullptr;
    auto convert = w.symbol<GDExtensionInterfaceGetVariantToTypeConstructor>("get_variant_to_type_constructor");
    convert(GDEXTENSION_VARIANT_TYPE_OBJECT)(&object, hover.data);
    return object;
}
}
extern "C" int x5_held_buttons(x5_window *w, int *mask, x5_win_error *error) {
    return attempt(error,[&] {
        x5_window::Value held(*w);
        w->run(w->service("Input"), "get_mouse_button_mask", nullptr, 0, held);
        require(w->type(held.data)==GDEXTENSION_VARIANT_TYPE_INT,"invalid mouse button mask");
        int64_t value{};w->as_int(&value,held.data);*mask=static_cast<int>(value);
    });
}
extern "C" int x5_held_modifiers(x5_window *w, int *alt, int *ctrl, int *shift, x5_win_error *e) {
    return attempt(e, [&]{
        auto input = w->service("Input");
        auto pressed = [&](int64_t key) {
            x5_window::Value arg(*w), held(*w);
            w->integer(arg.data, &key);
            arg.live = true;
            const GDExtensionConstVariantPtr args[]{arg.data};
            w->run(input, "is_key_pressed", args, 1, held);
            require(w->type(held.data) == GDEXTENSION_VARIANT_TYPE_BOOL, "invalid key state");
            return w->boolean(held.data) != 0;
        };

        constexpr int special = 1 << 22;
        *alt = pressed(special + 0x18);
        *ctrl = pressed(special + 0x16);
        *shift = pressed(special + 0x15);
    });
}
extern "C" int x5_refresh_cursor(x5_window *w, x5_win_error *failure) {
    return attempt(failure, [&]{
        x5_window::Value loop(*w), viewport(*w), result(*w);
        w->run(w->service("Engine"), "get_main_loop", nullptr, 0, loop);
        w->run(as_object(*w, loop), "get_root", nullptr, 0, viewport);
        w->run(as_object(*w, viewport), "update_mouse_cursor_state", nullptr, 0, result);
    });
}
extern "C" int x5_hover_control(x5_window *w, void *node, void **out, x5_win_error *e) {
    return attempt(e, [&]{ *out = hovered_control(*w, node); });
}
extern "C" int x5_ground_hover(x5_window* w,void* ground,int* active,float* out,x5_win_error* e){
    return attempt(e,[&]{
        x5_window::Value point(*w);
        auto convert=w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>("get_variant_to_type_constructor");
        auto owner=hovered_control(*w,ground);
        *active=owner==ground;
        if(!*active)return;
        w->run(ground,"get_local_mouse_position",nullptr,0,point);
        require(w->type(point.data)==GDEXTENSION_VARIANT_TYPE_VECTOR2,"invalid map cursor position");
        convert(GDEXTENSION_VARIANT_TYPE_VECTOR2)(out,point.data);
    });
}

extern "C" int x5_control_local_pointer(x5_window *w,void *node,uintptr_t token,x5_win_error *error) {
    return attempt(error,[&] {
        PointerBinding binding{w,token,node,false};binding.local_motion=true;
        connect_signal(*w,node,"gui_input",binding,pointer_call);
    });
}
