#include "root_extent.h"
namespace {
void *presentation_root(x5_window &w, x5_window::Value &root) {
    x5_window::Value tree(w);
    w.run(w.service("Engine"), "get_main_loop", nullptr, 0, tree);
    w.run(as_object(w, tree), "get_root", nullptr, 0, root);
    return as_object(w, root);
}
}
extern "C" int x5_window_viewable(x5_window *w, int *mapped, x5_win_error *error) {
    return attempt(error, [&] {
        require(w && w->attached() && mapped, "missing native window");
        *mapped = w->extent().mapped;
    });
}
extern "C" int x5_window_fit_area(x5_window *w, int32_t width, int32_t height, x5_box *usable, int32_t frame_extents[4],
                                   int32_t client_pos[2], x5_win_error *error) {
    return attempt(error, [&] {
        require(w && w->attached() && usable && frame_extents && client_pos,
                "missing mapped window work-area receiver");
        *usable = {};
        for (int i = 0; i < 4; ++i) frame_extents[i] = 0;
        client_pos[0] = client_pos[1] = 0;
        auto *display = w->service("DisplayServer");
        require(display != nullptr, "missing DisplayServer");
        auto convert = w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor");
        x5_window::Value win_id(*w), screen(*w), rect(*w);
        int64_t main_id = 0;
        w->integer(win_id.data, &main_id);
        win_id.live = true;
        const GDExtensionConstVariantPtr win_args[]{win_id.data};
        w->run(display, "window_get_current_screen", win_args, 1, screen);
        require(w->type(screen.data) == GDEXTENSION_VARIANT_TYPE_INT, "window_get_current_screen");
        const GDExtensionConstVariantPtr screen_args[]{screen.data};
        w->run(display, "screen_get_usable_rect", screen_args, 1, rect);
        require(w->type(rect.data) == GDEXTENSION_VARIANT_TYPE_RECT2I, "screen_get_usable_rect");
        int32_t raw_rect[4]{};
        auto read_rect2i = convert(GDEXTENSION_VARIANT_TYPE_RECT2I);
        require(read_rect2i != nullptr, "missing Rect2i converter");
        read_rect2i(raw_rect, rect.data);
        x5_window::Value spos(*w), ssize(*w);
        w->run(display, "screen_get_position", screen_args, 1, spos);
        w->run(display, "screen_get_size", screen_args, 1, ssize);
        require(w->type(spos.data) == GDEXTENSION_VARIANT_TYPE_VECTOR2I &&
                    w->type(ssize.data) == GDEXTENSION_VARIANT_TYPE_VECTOR2I,
                "screen_get_position/size");
        auto read_v2i = convert(GDEXTENSION_VARIANT_TYPE_VECTOR2I);
        require(read_v2i != nullptr, "missing Vector2i converter");
        int32_t p[2]{}, s[2]{};
        read_v2i(p, spos.data);
        read_v2i(s, ssize.data);
        const bool desktop = width == s[0] && height == s[1];
        if (!desktop && raw_rect[2] > 0 && raw_rect[3] > 0)
            *usable = {raw_rect[0], raw_rect[1], raw_rect[2], raw_rect[3]};
        else
            *usable = {p[0], p[1], s[0], s[1]};
        w->frame(frame_extents, client_pos);


        x5_window::Value root(*w), flag(*w), value(*w), out(*w);
        auto target = presentation_root(*w, root);
        int64_t borderless = 1;
        w->integer(flag.data, &borderless);
        flag.live = true;
        GDExtensionBool active = desktop;
        w->flag(value.data, &active);
        value.live = true;
        const GDExtensionConstVariantPtr args[]{flag.data, value.data};
        w->run(target, "set_flag", args, 2, out);
        if (desktop)
            std::fill_n(frame_extents, 4, 0);
    });
}
extern "C" int x5_root_input_enabled(x5_window *w, int enabled, x5_win_error *error) {
    return attempt(error, [&] {
        x5_window::Value root(*w), disabled(*w), result(*w);
        auto target = presentation_root(*w, root);
        x5_scene_arg value{};
        value.kind = X5_SCENE_BOOL;
        value.number = enabled == 0;
        arg(*w, disabled, value);
        const GDExtensionConstVariantPtr args[]{disabled.data};
        w->run(target, "set_disable_input", args, 1, result);
    });
}
extern "C" int x5_root_request_extent(x5_window *w, int32_t width, int32_t height,
                                       x5_win_error *error) {
    return attempt(error, [&] {
        require(w && width > 0 && height > 0, "invalid source extent");
        x5_window::Value root(*w), size(*w);
        auto target = presentation_root(*w, root);
        int32_t xy[]{width, height};
        auto make = w->symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>(
            "get_variant_from_type_constructor")(GDEXTENSION_VARIANT_TYPE_VECTOR2I);
        require(make != nullptr, "missing Vector2i constructor");
        make(size.data, xy);
        size.live = true;
        const GDExtensionConstVariantPtr args[]{size.data};
        x5_window::Value client(*w), content(*w);
        w->run(target, "set_size", args, 1, client);
        w->run(target, "set_content_scale_size", args, 1, content);
    });
}

extern "C" int x5_root_request_viewport_extent(x5_window *w, int32_t content_w, int32_t content_h,
                                               int resize_window, int32_t win_w, int32_t win_h,
                                               int move_window, int32_t win_x, int32_t win_y,
                                               int32_t min_w, int32_t min_h,
                                               x5_win_error *error) {
    return attempt(error, [&] {
        require(w && content_w > 0 && content_h > 0, "invalid viewport extent");
        x5_window::Value root(*w);
        auto target = presentation_root(*w, root);
        auto make_v2i = w->symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>(
            "get_variant_from_type_constructor")(GDEXTENSION_VARIANT_TYPE_VECTOR2I);
        require(make_v2i != nullptr, "missing Vector2i constructor");
        auto run_v2i = [&](void *obj, const char *method, int32_t a, int32_t b) {
            x5_window::Value val(*w), out(*w);
            int32_t xy[]{a, b};
            make_v2i(val.data, xy);
            val.live = true;
            const GDExtensionConstVariantPtr args[]{val.data};
            w->run(obj, method, args, 1, out);
        };
        if (min_w > 0 && min_h > 0) {
            run_v2i(target, "set_min_size", min_w, min_h);
        }
        if (resize_window) {
            require(win_w > 0 && win_h > 0, "invalid windowed extent");
            run_v2i(target, "set_size", win_w, win_h);
        }
        if (move_window) {
            auto *display = w->service("DisplayServer");
            require(display != nullptr, "missing DisplayServer");
            x5_window::Value pos(*w), win_id(*w), out(*w);
            int32_t xy[]{win_x, win_y};
            make_v2i(pos.data, xy);
            pos.live = true;
            int64_t main_id = 0;
            w->integer(win_id.data, &main_id);
            win_id.live = true;
            const GDExtensionConstVariantPtr args[]{pos.data, win_id.data};
            w->run(display, "window_set_position", args, 2, out);
        }
        run_v2i(target, "set_content_scale_size", content_w, content_h);
    });
}

extern "C" int x5_root_observe_extent(x5_window *w, void *world_viewport, x5_root_extent *out, x5_win_error *error) {
    return attempt(error, [&] {
        require(w && out && w->attached(), "missing mapped presentation window");
        x5_root_extent measured{};
        x5_window::Value root(*w), texture(*w), id(*w);
        auto target = presentation_root(*w, root);
        w->run(target, "get_texture", nullptr, 0, texture);
        auto image = as_object(*w, texture);
        w->run(target, "get_window_id", nullptr, 0, id);
        int64_t display_id = -1;
        require(w->type(id.data) == GDEXTENSION_VARIANT_TYPE_INT, "invalid root WindowID");
        w->as_int(&display_id, id.data);
        require(display_id == 0, "unexpected root WindowID");
        const GDExtensionConstVariantPtr args[]{id.data};
        auto convert = w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor");
        auto field = [&](void *obj, const char *name, GDExtensionVariantType type,
                         void *storage, const GDExtensionConstVariantPtr *argv = nullptr, int argc = 0) {
            x5_window::Value value(*w);
            w->run(obj, name, argv, argc, value);
            require(w->type(value.data) == type, name);
            auto extract = convert(type);
            require(extract != nullptr, name);
            extract(storage, value.data);
        };
        field(target, "get_instance_id", GDEXTENSION_VARIANT_TYPE_INT, &measured.window_id);
        field(target, "get_mode", GDEXTENSION_VARIANT_TYPE_INT, &measured.window_mode);
        field(target, "get_content_scale_mode", GDEXTENSION_VARIANT_TYPE_INT, &measured.content_scale_mode);
        field(target, "get_content_scale_aspect", GDEXTENSION_VARIANT_TYPE_INT, &measured.content_scale_aspect);
        field(target, "get_content_scale_stretch", GDEXTENSION_VARIANT_TYPE_INT, &measured.content_scale_stretch);
        double scale_factor = 0;
        field(target, "get_content_scale_factor", GDEXTENSION_VARIANT_TYPE_FLOAT, &scale_factor);
        measured.content_scale_factor = static_cast<float>(scale_factor);
        field(image, "get_instance_id", GDEXTENSION_VARIANT_TYPE_INT, &measured.texture_id);
        field(target, "get_size", GDEXTENSION_VARIANT_TYPE_VECTOR2I, measured.root);
        field(target, "get_content_scale_size", GDEXTENSION_VARIANT_TYPE_VECTOR2I, measured.content);
        field(w->service("DisplayServer"), "window_get_size", GDEXTENSION_VARIANT_TYPE_VECTOR2I,
              measured.display, args, 1);
        field(image, "get_width", GDEXTENSION_VARIANT_TYPE_INT, &measured.texture[0]);
        field(image, "get_height", GDEXTENSION_VARIANT_TYPE_INT, &measured.texture[1]);
        field(target, "get_visible_rect", GDEXTENSION_VARIANT_TYPE_RECT2, measured.visible);
        field(target, "get_final_transform", GDEXTENSION_VARIANT_TYPE_TRANSFORM2D, measured.transform);
        auto attributes = w->extent();
        x5_window::Value visible(*w);
        w->run(target, "is_visible", nullptr, 0, visible);
        require(w->type(visible.data) == GDEXTENSION_VARIANT_TYPE_BOOL, "invalid window visibility");
        measured.visible_root = w->boolean(visible.data) != 0;
        measured.mapped = attributes.mapped;
        if (world_viewport) {
            x5_window::Value world_texture(*w);
            w->run(world_viewport, "get_texture", nullptr, 0, world_texture);
            auto world_image = as_object(*w, world_texture);
            field(world_image, "get_width", GDEXTENSION_VARIANT_TYPE_INT, &measured.world_texture[0]);
            field(world_image, "get_height", GDEXTENSION_VARIANT_TYPE_INT, &measured.world_texture[1]);
        }
        measured.x11[0] = attributes.width;
        measured.x11[1] = attributes.height;
        *out = measured;
    });
}
