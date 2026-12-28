extern "C" int x5_polygon_triangle(x5_window *w, void *node, x5_texture *t,
                                   const float *xy, const float *uv,
                                   x5_win_error *f) {
  return attempt(f, [&] {
    auto set = [&](const char *method, const float *src) {
      x5_window::Value v(*w), out(*w);
      constexpr auto type = GDEXTENSION_VARIANT_TYPE_PACKED_VECTOR2_ARRAY;
      packed(*w, type, 3, v);
      std::memcpy(storage<GDExtensionInterfacePackedVector2ArrayOperatorIndex>(
                      *w, v, type, "packed_vector2_array_operator_index"),
                  src, 6 * sizeof(float));
      const GDExtensionConstVariantPtr args[]{v.data};
      w->run(node, method, args, 1, out);
    };
    set("set_polygon", xy);
    set("set_uv", uv);
    const GDExtensionConstVariantPtr args[]{t->object.data};
    x5_window::Value out(*w);
    w->run(node, "set_texture", args, 1, out);
  });
}
