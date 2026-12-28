#include "lighting.h"
extern "C" int x5_canvas_draw_index(x5_canvas_world *c, int32_t order,
                                    x5_win_error *f) {
  return attempt(f, [&] {
    auto &w = *c->w;
    x5_window::Value index(w), done(w);
    int64_t value = order;
    w.integer(index.data, &value);
    index.live = true;
    const GDExtensionConstVariantPtr args[]{c->rid.data, index.data};
    w.run(w.service("RenderingServer"), "canvas_item_set_draw_index", args, 2,
          done);
  });
}
extern "C" int x5_canvas_trilinear(x5_canvas_world *c, x5_win_error *e) {
  return attempt(e, [&] {
    auto &w = *c->w;
    x5_window::Value filter(w), done(w);
    int64_t value = 4;
    w.integer(filter.data, &value);
    filter.live = true;
    const GDExtensionConstVariantPtr args[]{c->rid.data, filter.data};
    w.run(w.service("RenderingServer"), "canvas_item_set_default_texture_filter",
          args, 2, done);
  });
}
struct x5_canvas_material {
  x5_window::Value ref;
  explicit x5_canvas_material(x5_window &w) : ref(w) {}
};
namespace {
void copy_material(x5_window::Value &to, const x5_window::Value &from) {
  to.owner.symbol<GDExtensionInterfaceVariantNewCopy>("variant_new_copy")(
      to.data, from.data);
  to.live = true;
}
}
extern "C" int x5_canvas_texture_uniform(x5_canvas_world *c,
                                         const char *uniform, x5_texture *t,
                                         x5_win_error *e) {
  return attempt(e, [&] {
    require(c && c->material && uniform && t,
            "missing canvas material/texture");
    auto &w = *c->w;
    x5_window::Value key(w), result(w);
    x5_scene_arg a{};
    a.kind = X5_SCENE_TEXT;
    a.text = uniform;
    a.length = std::strlen(uniform);
    arg(w, key, a);
    const GDExtensionConstVariantPtr args[]{key.data, t->object.data};
    w.run(as_object(w, *c->material), "set_shader_parameter", args, 2, result);
  });
}
extern "C" int x5_canvas_number_uniform(x5_canvas_world *c, const char *uniform,
                                        double v, x5_win_error *e) {
  return attempt(e, [&] {
    require(c && c->material && uniform, "missing canvas material");
    auto &w = *c->w;
    x5_window::Value key(w), result(w);
    x5_scene_arg a{};
    a.kind = X5_SCENE_TEXT;
    a.text = uniform;
    a.length = std::strlen(uniform);
    arg(w, key, a);
    x5_window::Value value(w);
    a.kind = X5_SCENE_REAL;
    a.real = v;
    arg(w, value, a);
    const GDExtensionConstVariantPtr args[]{key.data, value.data};
    w.run(as_object(w, *c->material), "set_shader_parameter", args, 2, result);
  });
}
extern "C" x5_canvas_material *x5_canvas_retain_material(x5_canvas_world *c,
                                                         x5_win_error *e) {
  std::unique_ptr<x5_canvas_material> out;
  if (!attempt(e, [&] {
        require(c && c->material, "missing retained material");
        out = std::make_unique<x5_canvas_material>(*c->w);
        copy_material(out->ref, *c->material);
      }))
    return nullptr;
  return out.release();
}
extern "C" int x5_canvas_use_material(x5_canvas_world *c,
                                      x5_canvas_material *material,
                                      x5_win_error *e) {
  return attempt(e, [&] {
    require(c && material && &material->ref.owner == c->w,
            "foreign canvas material");
    auto &w = *c->w;
    x5_window::Value rid(w), result(w);
    w.run(as_object(w, material->ref), "get_rid", nullptr, 0, rid);
    const GDExtensionConstVariantPtr args[]{c->rid.data, rid.data};
    auto keep = std::make_unique<x5_window::Value>(w);
    copy_material(*keep, material->ref);
    w.run(w.service("RenderingServer"), "canvas_item_set_material", args, 2,
          result);
    c->material = std::move(keep);
  });
}
extern "C" void x5_canvas_material_drop(x5_canvas_material *c) { delete c; }
