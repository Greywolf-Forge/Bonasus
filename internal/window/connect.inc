namespace {
template <class Binding>
void connect_signal(x5_window &w, void *obj, const char *name, Binding binding,
                    GDExtensionCallableCustomCall callback) {
  auto construct = w.symbol<GDExtensionInterfaceCallableCustomCreate2>(
      "callable_custom_create2");
  auto convert = w.symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>(
      "get_variant_from_type_constructor")(GDEXTENSION_VARIANT_TYPE_CALLABLE);
  auto drop = w.symbol<GDExtensionInterfaceVariantGetPtrDestructor>(
      "variant_get_ptr_destructor")(GDEXTENSION_VARIANT_TYPE_CALLABLE);
  alignas(std::max_align_t) std::byte raw[32]{};
  GDExtensionCallableCustomInfo2 info{};
  info.callable_userdata = new Binding(binding);
  info.token = &w;
  info.call_func = callback;
  info.free_func = [](void *u) { delete static_cast<Binding *>(u); };
  construct(raw, &info);
  std::unique_ptr<void, decltype(drop)> hold(raw, drop);
  x5_window::Value callable(w), key(w), result(w);
  convert(callable.data, raw);
  callable.live = true;
  x5_scene_arg s{};
  s.kind = X5_SCENE_TEXT;
  s.text = name;
  s.length = std::strlen(name);
  arg(w, key, s);
  const GDExtensionConstVariantPtr args[]{key.data, callable.data};
  w.run(obj, "connect", args, 2, result);
  require(int_result(w, result) == 0, "Godot rejected signal connection");
}
}
