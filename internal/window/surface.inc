#include "surface.h"
struct x5_canvas_world {
  x5_window *w;
  x5_window::Value rid;
  std::unique_ptr<x5_window::Value> material;
  explicit x5_canvas_world(x5_window &host) : w(&host), rid(host) {}
};
namespace {
void packed(x5_window &w, GDExtensionVariantType type, size_t count,
            x5_window::Value &out) {
  GDExtensionCallError error{};
  w.symbol<GDExtensionInterfaceVariantConstruct>("variant_construct")(
      type, out.data, nullptr, 0, &error);
  out.live = true;
  require(error.error == GDEXTENSION_CALL_OK,
          "packed array construction failed");
  if (!count)
    return;
  int64_t size = static_cast<int64_t>(count);
  x5_window::Value number(w), result(w);
  w.integer(number.data, &size);
  number.live = true;
  const GDExtensionConstVariantPtr a[]{number.data};
  x5_window::Name method(w, "resize");
  w.call(out.data, method.data, a, 1, result.data, &error);
  result.live = true;
  require(error.error == GDEXTENSION_CALL_OK && int_result(w, result) == 0,
          "packed array resize failed");
}
template <class Fn>
void *storage(x5_window &w, x5_window::Value &value,
              GDExtensionVariantType type, const char *symbol) {
  auto get = w.symbol<GDExtensionInterfaceVariantGetPtrInternalGetter>(
      "variant_get_ptr_internal_getter")(type);
  require(get, "no packed storage accessor");
  void *result = w.symbol<Fn>(symbol)(get(value.data), 0);
  require(result, "no packed storage");
  return result;
}
}
extern "C" x5_canvas_world *x5_canvas_begin(x5_window *w, void *node,
                                            x5_win_error *e) {
  std::unique_ptr<x5_canvas_world> scene;
  if (!attempt(e, [&] {
        scene = std::make_unique<x5_canvas_world>(*w);
        x5_window::Value parent(*w), ignored(*w);
        w->run(node, "get_canvas_item", nullptr, 0, parent);
        auto server = w->service("RenderingServer");
        w->run(server, "canvas_item_create", nullptr, 0, scene->rid);
        require(w->type(scene->rid.data) == GDEXTENSION_VARIANT_TYPE_RID,
                "no canvas RID");
        const GDExtensionConstVariantPtr link[]{scene->rid.data, parent.data};
        try {
          w->run(server, "canvas_item_set_parent", link, 2, ignored);
        } catch (...) {
          x5_window::Value res(*w);
          w->run(server, "free_rid", link, 1, res);
          throw;
        }
      }))
    return nullptr;
  return scene.release();
}
extern "C" x5_shader *x5_shader_new(x5_window *w, const char *code, x5_win_error *e) {
  std::unique_ptr<x5_shader> shader;
  if (!attempt(e,[&] {
    require(w && code,"missing shader source");
    shader=std::make_unique<x5_shader>(*w);
    instantiate_resource(*w,"Shader",shader->ref);
    x5_window::Value source(*w), status(*w);
    x5_scene_arg a{}; a.kind=X5_SCENE_TEXT; a.text=code; a.length=std::strlen(code);
    arg(*w,source,a);
    const GDExtensionConstVariantPtr text[]{source.data};
    w->run(as_object(*w,shader->ref),"set_code",text,1,status);
  })) return nullptr;
  return shader.release();
}
extern "C" int x5_shader_prepare(x5_shader *shader, x5_win_error *e) {
  return attempt(e, [&] {
    auto &w = shader->ref.owner;
    x5_window::Value rid(w);
    w.run(as_object(w, shader->ref), "get_rid", nullptr, 0, rid);
    require(w.type(rid.data) == GDEXTENSION_VARIANT_TYPE_RID, "missing canvas shader RID");
  });
}
extern "C" void x5_shader_drop(x5_shader *s) { delete s; }
extern "C" int x5_canvas_bind_shader(x5_canvas_world *c,x5_shader *shader,x5_win_error *e) {
  return attempt(e,[&] {
    require(c && shader && &shader->ref.owner==c->w,"foreign canvas shader");
    auto &w=*c->w; x5_window::Value rid(w),bound(w),applied(w);
    auto material=std::make_unique<x5_window::Value>(w);
    instantiate_resource(w,"ShaderMaterial",*material);
    const GDExtensionConstVariantPtr sh[]{shader->ref.data};
    w.run(as_object(w,*material),"set_shader",sh,1,bound);
    w.run(as_object(w,*material),"get_rid",nullptr,0,rid);
    const GDExtensionConstVariantPtr args[]{c->rid.data,rid.data};
    w.run(w.service("RenderingServer"),"canvas_item_set_material",args,2,applied);
    c->material=std::move(material);
  });
}
extern "C" int x5_canvas_colored_batch(x5_canvas_world *c, x5_texture *texture,
                               const x5_world_vertex *v,const float *colors_in, size_t n,
                               const int32_t *idx, size_t ni, x5_win_error *e) {
  return attempt(e, [&] {
    require(n > 0 && ni > 0 && n <= INT32_MAX && ni <= INT32_MAX,
            "unsupported native canvas batch index width");
    auto &w = *c->w;
    x5_window::Value points(w), uvs(w), cols(w), indices(w), bones(w),
        weights(w), rid(w), ignored(w);
    constexpr auto i32 = GDEXTENSION_VARIANT_TYPE_PACKED_INT32_ARRAY;
    constexpr auto v2 = GDEXTENSION_VARIANT_TYPE_PACKED_VECTOR2_ARRAY;
    constexpr auto colors = GDEXTENSION_VARIANT_TYPE_PACKED_COLOR_ARRAY;
    packed(w, i32, ni, indices);
    packed(w, v2, n, points);
    packed(w, v2, n, uvs);
    packed(w, colors, n, cols);
    packed(w, i32, 0, bones);
    packed(w, GDEXTENSION_VARIANT_TYPE_PACKED_FLOAT32_ARRAY, 0, weights);
    auto *xy = static_cast<float *>(
        storage<GDExtensionInterfacePackedVector2ArrayOperatorIndex>(
            w, points, v2, "packed_vector2_array_operator_index"));
    auto *uv = static_cast<float *>(
        storage<GDExtensionInterfacePackedVector2ArrayOperatorIndex>(
            w, uvs, v2, "packed_vector2_array_operator_index"));
    auto *rgba = static_cast<float *>(
        storage<GDExtensionInterfacePackedColorArrayOperatorIndex>(
            w, cols, colors, "packed_color_array_operator_index"));
    std::memcpy(storage<GDExtensionInterfacePackedInt32ArrayOperatorIndex>(
                    w, indices, i32, "packed_int32_array_operator_index"),
                idx, ni * sizeof(*idx));
    for (size_t i = 0; i < n; ++i) {
      *xy++ = v[i].x;
      *xy++ = v[i].y;
      *uv++ = v[i].u;
      *uv++ = v[i].v;
      if(colors_in){
        std::copy_n(colors_in + 4*i,4,rgba);
        rgba+=4;
      } else {
        *rgba++=v[i].light;*rgba++=v[i].light;*rgba++=v[i].light;*rgba++=1.0f;
      }
    }
    if (texture) w.run(as_object(w, texture->object), "get_rid", nullptr, 0, rid);
    const GDExtensionConstVariantPtr args[]{
        c->rid.data, indices.data, points.data,  cols.data,
        uvs.data,    bones.data,   weights.data, rid.data};
    w.run(w.service("RenderingServer"), "canvas_item_add_triangle_array", args,
          texture ? 8 : 7, ignored);
  });
}
extern "C" int x5_canvas_batch(x5_canvas_world *c,x5_texture *t,const x5_world_vertex *v,size_t n,const int32_t *idx,size_t ni,x5_win_error *e) {
 return x5_canvas_colored_batch(c,t,v,nullptr,n,idx,ni,e);
}
extern "C" int x5_canvas_tint(x5_canvas_world *p,float r,float g,float b,float alpha,x5_win_error *e) {
    return attempt(e,[&]{
        auto &w=*p->w; x5_window::Value color(w),status(w);
        float rgba[]{r,g,b,alpha};
        w.color(color.data,rgba);color.live=true;
        const GDExtensionConstVariantPtr a[]{p->rid.data,color.data};
        w.run(w.service("RenderingServer"),"canvas_item_set_modulate",a,2,status);
    });
}
extern "C" int x5_canvas_clear(x5_canvas_world *p,x5_win_error *e) {
    return attempt(e,[&]{
        auto &w=*p->w; x5_window::Value status(w);
        const GDExtensionConstVariantPtr a[]{p->rid.data};
        w.run(w.service("RenderingServer"),"canvas_item_clear",a,1,status);
    });
}
extern "C" int x5_canvas_end(x5_canvas_world *p, x5_win_error *e) {
  std::unique_ptr<x5_canvas_world> scene(p);
  return attempt(e, [&] {
    auto &w = *p->w;
    x5_window::Value result(w);
    const GDExtensionConstVariantPtr a[]{p->rid.data};
    w.run(w.service("RenderingServer"), "free_rid", a, 1, result);
  });
}
namespace {
struct WindowCrossing {
  x5_window *window;
  bool inside;
};
void window_crossing(void *data, const GDExtensionConstVariantPtr *,
                     GDExtensionInt n, GDExtensionVariantPtr,
                     GDExtensionCallError *error) noexcept {
  auto &event = *static_cast<WindowCrossing *>(data);
  error->error = n ? GDEXTENSION_CALL_ERROR_INVALID_ARGUMENT : GDEXTENSION_CALL_OK;
  if (!n) event.window->mouse_in_window = event.inside;
}

void flight_mouse(x5_window &w, void *owner) {
  if (owner == w.flight_mouse_owner) return;
  auto input = w.service("Input");
  if (owner && !w.flight_mouse_owner) {
    x5_window::Value mode(w);
    w.run(input, "get_mouse_mode", nullptr, 0, mode);
    w.previous_mouse_mode = int_result(w, mode);
  }
  int64_t target = owner ? 2 : w.previous_mouse_mode;
  x5_window::Value value(w), result(w);
  w.integer(value.data, &target);
  value.live = true;
  const GDExtensionConstVariantPtr args[]{value.data};
  w.run(input, "set_mouse_mode", args, 1, result);
  w.flight_motion[0] = w.flight_motion[1] = 0;
  w.flight_mouse_owner = owner;
}
}
extern "C" int x5_map_mouse_release(x5_window *w, void *node, x5_win_error *e) {
  return attempt(e, [&] {
    if (w->flight_mouse_owner == node) flight_mouse(*w, nullptr);
  });
}
extern "C" int x5_map_input_read(x5_window *w, void *node, int capture, int letters, x5_map_input *out, x5_win_error *e) {
  *out = {};
  return attempt(e, [&] {
    if (!w->map_input_window) {
      x5_window::Value view(*w);
      w->run(node, "get_window", nullptr, 0, view);
      auto *window = as_object(*w, view);
      connect_signal(*w, window, "mouse_entered", WindowCrossing{w, true}, window_crossing);
      connect_signal(*w, window, "mouse_exited", WindowCrossing{w, false}, window_crossing);
      w->mouse_in_window = hovered_control(*w, node) != nullptr;
      w->map_input_window = window;
    }
    auto *window = w->map_input_window;
    x5_window::Value focus(*w), mode(*w);
    w->run(window, "has_focus", nullptr, 0, focus);
    out->focused = w->boolean(focus.data) != 0;
    flight_mouse(*w, out->focused && capture ? node : nullptr);
    if (!out->focused) return;
    if (w->flight_mouse_owner) {
      out->captured = 1;
      for (int i = 0; i < 2; ++i) {
        out->relative[i] = w->flight_motion[i];
        w->flight_motion[i] = 0;
      }
    }
    auto input = w->service("Input");

    auto key_held = [&](int64_t value) {
      x5_window::Value key(*w), state(*w);
      w->integer(key.data, &value);
      key.live = true;
      const GDExtensionConstVariantPtr args[]{key.data};
      w->run(input, "is_physical_key_pressed", args, 1, state);
      require(w->type(state.data) == GDEXTENSION_VARIANT_TYPE_BOOL, "invalid physical key state");
      return w->boolean(state.data) != 0;
    };
    auto held = [&](int code) { return key_held((1 << 22) + code); };
    out->left = held(15); out->up = held(16); out->right = held(17); out->down = held(18);
    out->page_up = held(19); out->page_down = held(20);

    if (letters && !held(0x15) && !held(0x16) && !held(0x18)) out->letters = key_held('W') | key_held('A') << 1 | key_held('S') << 2 | key_held('D') << 3;
    w->run(window, "get_mode", nullptr, 0, mode);
    out->window_mode = int_result(*w, mode);
    out->inside = w->mouse_in_window;
    if (out->inside) {
      x5_window::Value xy(*w);
      w->run(window, "get_mouse_position", nullptr, 0, xy);
      require(w->type(xy.data) == GDEXTENSION_VARIANT_TYPE_VECTOR2, "invalid window mouse position");
      w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>("get_variant_to_type_constructor")
          (GDEXTENSION_VARIANT_TYPE_VECTOR2)(out->mouse, xy.data);
    }
  });
}
