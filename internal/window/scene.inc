namespace {
void arg(x5_window &w, x5_window::Value &value, const x5_scene_arg &a) {
    GDExtensionBool boolean = a.number != 0;
    float v2[2]{a.x, a.y};
    float v3[3]{a.x,a.y,a.z};
    auto number = a.number;
    auto real = a.real;
    auto node = a.node;
    switch (a.kind) {
    case X5_SCENE_INT:
        w.integer(value.data, &number);
        break;
    case X5_SCENE_BOOL:
        w.flag(value.data, &boolean);
        break;
    case X5_SCENE_REAL:
        w.real(value.data, &real);
        break;
    case X5_SCENE_VEC2:
        w.vector2(value.data, v2);
        break;
    case X5_SCENE_VEC3:
        w.vector3(value.data,v3);break;
    case X5_SCENE_VEC4: {
        float words[4]{a.x, a.y, a.z, a.w};
        require(w.vector4, "missing Vector4 constructor");
        w.vector4(value.data, words);
        break;
    }
    case X5_SCENE_COLOR: {
        float rgba[4]{a.x, a.y, a.z, a.w};
        w.color(value.data, rgba);
        break;
    }
    case X5_SCENE_NODE:
        w.object(value.data, &node);
        break;
    case X5_SCENE_TEXT: {
        auto drop = w.drop_string;
        alignas(void *) std::byte raw[sizeof(void *)]{};
        const auto status = w.new_utf8(raw, a.text, static_cast<GDExtensionInt>(a.length));
        std::unique_ptr<void, decltype(drop)> owned(raw, drop);
        require(status == 0, "invalid Godot UTF-8 argument");
        w.text(value.data, raw);
        break;
    }
    default:
        throw std::runtime_error("unknown scene argument kind");
    }
    value.live = true;
}


GDExtensionConstVariantPtr bridge_field_key(x5_window &w, const char *name) {
    w.lookup.assign(name);
    auto &key = w.field_keys.try_emplace(w.lookup, w).first->second;
    if (!key.live) {
        x5_scene_arg a{};
        a.kind = X5_SCENE_TEXT;
        a.text = name;
        a.length = w.lookup.size();
        arg(w, key, a);
    }
    return key.data;
}
void *as_object(x5_window &w, x5_window::Value &v) {
    require(w.type(v.data) == GDEXTENSION_VARIANT_TYPE_OBJECT, "Godot did not return an object");
    auto read = w.as_object_ptr;
    void *result = nullptr;
    read(&result, v.data);
    require(result != nullptr, "Godot returned a null object");
    return result;
}
}


extern "C" int x5_scene_copy_property(x5_window *w,void *source,const char *getter,void *dest,const char *setter,x5_win_error *e) {
    return attempt(e,[&]{
        x5_window::Value value(*w),out(*w);
        w->run(source,getter,nullptr,0,value);
        const GDExtensionConstVariantPtr args[]{value.data};
        w->run(dest,setter,args,1,out);
    });
}
extern "C" int x5_scene_make(x5_window *w, const char *name, void **out, x5_win_error *e) {
    return attempt(e, [&] {
        x5_window::Value cls(*w), result(*w);
        x5_scene_arg a{};
        a.kind = X5_SCENE_TEXT;
        a.text = name;
        a.length = std::strlen(name);
        arg(*w, cls, a);
        const GDExtensionConstVariantPtr args[]{cls.data};
        w->run(w->service("ClassDB"), "instantiate", args, 1, result);
        *out = as_object(*w, result);
    });
}
extern "C" int x5_scene_parent(x5_window *w, void **out, x5_win_error *e) {
    return attempt(e, [&] {
        x5_window::Value loop(*w), scene(*w);
        w->run(w->service("Engine"), "get_main_loop", nullptr, 0, loop);
        w->run(as_object(*w, loop), "get_current_scene", nullptr, 0, scene);
        *out = as_object(*w, scene);
    });
}

extern "C" int x5_scene_borrow_node(x5_window *w, void *node, const char *getter, void **out, x5_win_error *e) {
    return attempt(e, [&] {
        x5_window::Value result(*w);
        w->run(node, getter, nullptr, 0, result);
        *out = as_object(*w, result);
    });
}


extern "C" int x5_scene_borrow_nullable_node(x5_window *w, void *node, const char *getter, void **out, x5_win_error *e) {
    *out = nullptr;
    return attempt(e, [&] {
        x5_window::Value result(*w);
        w->run(node, getter, nullptr, 0, result);
        if (w->type(result.data) == GDEXTENSION_VARIANT_TYPE_NIL) return;
        require(w->type(result.data) == GDEXTENSION_VARIANT_TYPE_OBJECT, "Godot did not return an object or nil");
        auto read = w->as_object_ptr;
        read(out, result.data);
    });
}

extern "C" int x5_scene_borrow_child(x5_window *w, void *node, int64_t index, void **out, x5_win_error *e) {
    return attempt(e, [&] {
        x5_window::Value ordinal(*w), result(*w);
        x5_scene_arg value{};
        value.kind = X5_SCENE_INT;
        value.number = index;
        arg(*w, ordinal, value);
        const GDExtensionConstVariantPtr args[]{ordinal.data};
        w->run(node, "get_child", args, 1, result);
        *out = as_object(*w, result);
    });
}


extern "C" int x5_scene_borrow_internal_child(x5_window *w, void *node, int64_t index, void **out, x5_win_error *e) {
    return attempt(e, [&] {
        x5_window::Value ordinal(*w), internal(*w), result(*w);
        x5_scene_arg value{}, include{};
        value.kind = X5_SCENE_INT; value.number = index;
        include.kind = X5_SCENE_BOOL; include.number = 1;
        arg(*w, ordinal, value); arg(*w, internal, include);
        const GDExtensionConstVariantPtr args[]{ordinal.data, internal.data};
        w->run(node, "get_child", args, 2, result);
        *out = as_object(*w, result);
    });
}
extern "C" int x5_scene_focus_owner(x5_window *w, void *node, void **out, x5_win_error *e) {
    return attempt(e, [&] {
        x5_window::Value viewport(*w), focus(*w);
        w->run(node, "get_viewport", nullptr, 0, viewport);
        w->run(as_object(*w, viewport), "gui_get_focus_owner", nullptr, 0, focus);
        *out = nullptr;
        if (w->type(focus.data) == GDEXTENSION_VARIANT_TYPE_NIL) return;
        require(w->type(focus.data) == GDEXTENSION_VARIANT_TYPE_OBJECT, "Godot focus is not an object");
        auto read = w->as_object_ptr;
        read(out, focus.data);
    });
}


extern "C" int x5_scene_normal_rows(x5_window *w,const x5_normal_target *targets,size_t count,
                                    const float *rows,int normalize,x5_win_error *e) {
    return attempt(e,[&] {
        require(w && targets && count && rows,"missing normal matrix receiver");
        bool packed=false, scalar=false;
        for(size_t j=0;j<count;++j) {
            require(targets[j].material,"missing normal material");
            if(targets[j].packed)packed=true;else scalar=true;
        }
        x5_window::Value projection(*w);
        if (packed) {
            require(w->projection,"missing packed normal matrix constructor");
            float cols[16]{};
            for(int i=0;i<3;i++) std::copy_n(rows+i*3,3,cols+i*4);
            cols[15]=normalize ? 1.f : 0.f;
            w->projection(projection.data,cols);
            projection.live=true;
        }
        const char *names[]{"current_normal_x","current_normal_y","current_normal_z","current_normalize"};
        for (int i=0;i<(scalar?4:1);i++) {
            x5_window::Value value(*w);
            x5_scene_arg a{};
            if (i<3) {
                a.kind=X5_SCENE_VEC3;
                a.x=rows[3*i]; a.y=rows[3*i+1]; a.z=rows[3*i+2];
            } else {
                a.kind=X5_SCENE_BOOL;
                a.number=normalize;
            }
            if (scalar) arg(*w,value,a);
            for (size_t j=0;j<count;j++) {
                const auto &target=targets[j];
                if (target.packed && i!=0) continue;
                x5_window::Value result(*w);
                const GDExtensionConstVariantPtr args[]{
                    bridge_field_key(*w,target.packed?"x5_normal_rows":names[i]),
                    target.packed?projection.data:value.data};
                w->run(target.material,"set_shader_parameter",args,2,result);
            }
        }
    });
}
extern "C" int x5_scene_call(x5_window *w, void *node, const char *method, size_t buffer_size, const x5_scene_arg *args,
                             size_t count, int64_t *integer, x5_win_error *e) {
    return attempt(e, [&] {
        x5_window::Value result(*w);

        auto convert = [&](x5_window::Value &value, const x5_scene_arg &input) {
            if (input.kind != X5_SCENE_TEXT) return arg(*w, value, input);
            require(input.number >= 0 && size_t(input.number) < buffer_size &&
                    input.length < buffer_size - size_t(input.number), "invalid scene text range");
            auto text = input;
            text.text = method + input.number;
            arg(*w, value, text);
        };

        if (count <= 2) {
            x5_window::Value first(*w), second(*w);
            if (count) convert(first, args[0]);
            if (count == 2) convert(second, args[1]);
            const GDExtensionConstVariantPtr inputs[]{first.data, second.data};
            w->run(node, method, count ? inputs : nullptr, static_cast<int>(count), result);
        } else {
            std::vector<std::unique_ptr<x5_window::Value>> storage;
            std::vector<GDExtensionConstVariantPtr> inputs;
            storage.reserve(count);
            inputs.reserve(count);
            for (size_t i = 0; i < count; ++i) {
                storage.push_back(std::make_unique<x5_window::Value>(*w));
                convert(*storage.back(), args[i]);
                inputs.push_back(storage.back()->data);
            }
            w->run(node, method, inputs.data(), static_cast<int>(count), result);
        }
        if (integer) {
            if (w->type(result.data) == GDEXTENSION_VARIANT_TYPE_BOOL) {
                *integer = w->boolean(result.data) != 0;
            } else {
                require(w->type(result.data) == GDEXTENSION_VARIANT_TYPE_INT,
                        "Godot did not return an integer or boolean");
                w->as_int(integer, result.data);
            }
        }
    });
}

extern "C" int x5_scene_real(x5_window *w, void *node, const char *getter, double *out, x5_win_error *e) {
    return attempt(e, [&] {
        require(node && getter && out, "missing scalar getter");
        x5_window::Value value(*w);
        w->run(node, getter, nullptr, 0, value);
        require(w->type(value.data) == GDEXTENSION_VARIANT_TYPE_FLOAT, "native getter is not Float");
        w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_FLOAT)(out, value.data);
    });
}
extern "C" int x5_scene_vec2(x5_window *w, void *node, const char *getter,
                              float out_xy[2], x5_win_error *e) {
    return attempt(e, [&] {
        require(w && node && getter && out_xy, "missing vector getter");
        x5_window::Value value(*w);
        w->run(node, getter, nullptr, 0, value);
        require(w->type(value.data) == GDEXTENSION_VARIANT_TYPE_VECTOR2,
                "native getter is not Vector2");
        auto convert = w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_VECTOR2);
        require(convert != nullptr, "missing Vector2 conversion");
        convert(out_xy, value.data);
    });
}
extern "C" int x5_scene_stylebox_margins(x5_window *w, void *control,
        const char *style_name, float margins[4], x5_win_error *e) {
    return attempt(e, [&] {
        require(w && control && style_name && margins, "missing StyleBox margin read");
        x5_window::Value name(*w), style(*w);
        x5_scene_arg a{};
        a.kind = X5_SCENE_TEXT; a.text = style_name; a.length = std::strlen(style_name);
        arg(*w, name, a);
        const GDExtensionConstVariantPtr get_args[]{name.data};
        w->run(control, "get_theme_stylebox", get_args, 1, style);
        auto object = as_object(*w, style);
        auto convert = w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_FLOAT);
        require(convert != nullptr, "missing Float conversion");
        for (int side = 0; side < 4; ++side) {
            x5_window::Value index(*w), value(*w);
            a.kind = X5_SCENE_INT; a.number = side; arg(*w, index, a);
            const GDExtensionConstVariantPtr args[]{index.data};
            w->run(object, "get_margin", args, 1, value);
            require(w->type(value.data) == GDEXTENSION_VARIANT_TYPE_FLOAT,
                    "StyleBox margin is not Float");
            double margin = 0;
            convert(&margin, value.data);
            margins[side] = static_cast<float>(margin);
        }
    });
}


extern "C" int x5_scene_clone_stylebox_margins(x5_window *w, void *control,
        const char *style_name, unsigned side_mask, const float margins[4], x5_win_error *e) {
    return attempt(e, [&] {
        require(w && control && style_name && margins && side_mask && !(side_mask & ~15u),
                "missing StyleBox margin projection");
        x5_window::Value name(*w), original(*w), deep(*w), copy(*w);
        x5_scene_arg a{};
        a.kind = X5_SCENE_TEXT; a.text = style_name; a.length = std::strlen(style_name);
        arg(*w, name, a);
        const GDExtensionConstVariantPtr get_args[]{name.data};
        w->run(control, "get_theme_stylebox", get_args, 1, original);
        auto original_object = as_object(*w, original);
        a.kind = X5_SCENE_BOOL; a.number = 0; arg(*w, deep, a);
        const GDExtensionConstVariantPtr duplicate_args[]{deep.data};
        w->run(original_object, "duplicate", duplicate_args, 1, copy);
        auto copy_object = as_object(*w, copy);
        require(copy_object != original_object, "StyleBox duplicate retained original identity");
        for (int side = 0; side < 4; ++side) {
            if (!(side_mask & (1u << side))) continue;
            x5_window::Value index(*w), margin(*w), out(*w);
            a.kind = X5_SCENE_INT; a.number = side; arg(*w, index, a);
            a.kind = X5_SCENE_REAL; a.real = margins[side]; arg(*w, margin, a);
            const GDExtensionConstVariantPtr set_args[]{index.data, margin.data};
            w->run(copy_object, "set_content_margin", set_args, 2, out);
        }
        x5_window::Value out(*w);
        const GDExtensionConstVariantPtr set_args[]{name.data, copy.data};
        w->run(control, "add_theme_stylebox_override", set_args, 2, out);
    });
}
extern "C" int x5_scene_text(x5_window *w, void *node, char **out, size_t *length, x5_win_error *error) {
    *out = nullptr;
    *length = 0;
    return attempt(error, [&] {
        require(node != nullptr, "missing text receiver");
        x5_window::Value value(*w);
        w->run(node, "get_text", nullptr, 0, value);
        require(w->type(value.data) == GDEXTENSION_VARIANT_TYPE_STRING, "get_text did not return a string");
        auto convert = w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_STRING);
        auto drop = w->drop_string;
        require(convert && drop, "missing Godot string ABI");
        alignas(void *) std::byte raw[sizeof(void *)]{};
        convert(raw, value.data);
        std::unique_ptr<void, decltype(drop)> hold(raw, drop);
        auto utf8 = w->symbol<GDExtensionInterfaceStringToUtf8Chars>("string_to_utf8_chars");
        const auto count = utf8(raw, nullptr, 0);
        require(count >= 0, "invalid get_text UTF-8 length");
        if (!count) return;
        std::unique_ptr<char, decltype(&std::free)> bytes(
            static_cast<char *>(std::malloc(static_cast<size_t>(count))), std::free);
        if (!bytes) throw std::bad_alloc();
        require(utf8(raw, bytes.get(), count) == count, "incomplete get_text UTF-8");
        *length = static_cast<size_t>(count);
        *out = bytes.release();
    });
}
extern "C" int x5_scene_shader_vec3(x5_window *w, void *material, const char *name,
                                     size_t length, float *xyz, x5_win_error *e) {
    return attempt(e, [&] {
        require(material && name && xyz, "missing ShaderMaterial vector read");
        x5_window::Value key(*w), value(*w);
        x5_scene_arg input{};
        input.kind = X5_SCENE_TEXT;
        input.text = name;
        input.length = length;
        arg(*w, key, input);
        const GDExtensionConstVariantPtr args[]{key.data};
        w->run(material, "get_shader_parameter", args, 1, value);
        require(w->type(value.data) == GDEXTENSION_VARIANT_TYPE_VECTOR3,
                "ShaderMaterial parameter is not Vector3");
        w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_VECTOR3)(xyz, value.data);
    });
}


extern "C" int x5_scene_shader_real(x5_window *w, void *material, const char *name,
                                     size_t length, double *real, x5_win_error *e) {
    return attempt(e, [&] {
        require(material && name && real, "missing ShaderMaterial scalar read");
        x5_window::Value key(*w), value(*w);
        x5_scene_arg input{};
        input.kind = X5_SCENE_TEXT;
        input.text = name;
        input.length = length;
        arg(*w, key, input);
        const GDExtensionConstVariantPtr args[]{key.data};
        w->run(material, "get_shader_parameter", args, 1, value);
        require(w->type(value.data) == GDEXTENSION_VARIANT_TYPE_FLOAT,
                "ShaderMaterial parameter is not Float");
        w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_FLOAT)(real, value.data);
    });
}


extern "C" int x5_scene_shader_object_id(x5_window *w, void *material, const char *name,
                                           size_t length, uint64_t *object_id, x5_win_error *e) {
    return attempt(e, [&] {
        require(w && material && name && object_id, "missing ShaderMaterial object read");
        x5_window::Value key(*w), value(*w), identity(*w);
        x5_scene_arg input{};
        input.kind = X5_SCENE_TEXT;
        input.text = name;
        input.length = length;
        arg(*w, key, input);
        const GDExtensionConstVariantPtr args[]{key.data};
        w->run(material, "get_shader_parameter", args, 1, value);
        if(w->type(value.data) == GDEXTENSION_VARIANT_TYPE_NIL) {
            *object_id = 0;
            return;
        }
        require(w->type(value.data) == GDEXTENSION_VARIANT_TYPE_OBJECT,
                "ShaderMaterial parameter is neither Object nor NIL");
        w->run(as_object(*w, value), "get_instance_id", nullptr, 0, identity);
        require(w->type(identity.data) == GDEXTENSION_VARIANT_TYPE_INT,
                "ShaderMaterial object has no instance ID");
        int64_t id{};
        w->as_int(&id, identity.data);
        require(id != 0, "ShaderMaterial parameter has an invalid Object instance ID");
        *object_id = static_cast<uint64_t>(id);
    });
}


extern "C" int x5_scene_active_material_id(x5_window *w, void *instance, int64_t surface,
                                            uint64_t *object_id, x5_win_error *e) {
    return attempt(e, [&] {
        require(w && instance && surface >= 0 && object_id, "missing active material read");
        x5_window::Value ordinal(*w), value(*w), identity(*w);
        x5_scene_arg input{};
        input.kind = X5_SCENE_INT;
        input.number = surface;
        arg(*w, ordinal, input);
        const GDExtensionConstVariantPtr args[]{ordinal.data};
        w->run(instance, "get_active_material", args, 1, value);
        require(w->type(value.data) == GDEXTENSION_VARIANT_TYPE_OBJECT,
                "MeshInstance active material is not an Object");
        w->run(as_object(*w, value), "get_instance_id", nullptr, 0, identity);
        require(w->type(identity.data) == GDEXTENSION_VARIANT_TYPE_INT,
                "MeshInstance active material has no instance ID");
        int64_t id{};
        w->as_int(&id, identity.data);
        require(id != 0, "MeshInstance active material has an invalid instance ID");
        *object_id = static_cast<uint64_t>(id);
    });
}
extern "C" int x5_scene_camera_project(x5_window *w, void *camera,
                                        const float *xyz, float *xy, x5_win_error *e) {
    return attempt(e, [&] {
        require(camera && xyz && xy, "missing Camera3D projection input");
        x5_window::Value point(*w), value(*w);
        x5_scene_arg input{};
        input.kind = X5_SCENE_VEC3;
        input.x = xyz[0];
        input.y = xyz[1];
        input.z = xyz[2];
        arg(*w, point, input);
        const GDExtensionConstVariantPtr args[]{point.data};
        w->run(camera, "unproject_position", args, 1, value);
        require(w->type(value.data) == GDEXTENSION_VARIANT_TYPE_VECTOR2,
                "Camera3D projection is not Vector2");
        w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_VECTOR2)(xy, value.data);
    });
}
extern "C" int x5_control_connect(x5_window *w, void *source, const char *signal, void *target,
                                  const char *method, x5_win_error *error) {
    return attempt(error, [&] {
        x5_window::Value object(*w), key(*w), function(*w), callable(*w), result(*w);
        w->object(object.data, &target);
        object.live = true;
        x5_window::Name method_name(*w, method), signal_name(*w, signal);
        auto name = w->symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>(
            "get_variant_from_type_constructor")(GDEXTENSION_VARIANT_TYPE_STRING_NAME);
        name(function.data, method_name.data);
        function.live = true;
        name(key.data, signal_name.data);
        key.live = true;
        const GDExtensionConstVariantPtr binding[]{object.data, function.data};
        GDExtensionCallError ec{};
        w->symbol<GDExtensionInterfaceVariantConstruct>("variant_construct")(
            GDEXTENSION_VARIANT_TYPE_CALLABLE, callable.data, binding, 2, &ec);
        callable.live = true;
        require(ec.error == GDEXTENSION_CALL_OK, "cannot construct native control callable");
        const GDExtensionConstVariantPtr args[]{key.data, callable.data};
        w->run(source, "connect", args, 2, result);
        int64_t status = -1;
        require(w->type(result.data) == GDEXTENSION_VARIANT_TYPE_INT, "unexpected signal status");
        w->as_int(&status, result.data);
        require(status == 0, "native control signal connection refused");
    });
}
extern "C" int x5_control_mouse(x5_window *w, void *node, float *xy, x5_win_error *error) {
    return attempt(error, [&] {
        x5_window::Value point(*w);
        w->run(node, "get_local_mouse_position", nullptr, 0, point);
        require(w->type(point.data) == GDEXTENSION_VARIANT_TYPE_VECTOR2, "control mouse coordinate unavailable");
        w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_VECTOR2)(xy, point.data);
    });
}
extern "C" int x5_control_rect(x5_window *w, void *node, float *xywh, x5_win_error *error) {
    return attempt(error, [&] {
        x5_window::Value rect(*w);
        w->run(node, "get_global_rect", nullptr, 0, rect);
        require(w->type(rect.data) == GDEXTENSION_VARIANT_TYPE_RECT2, "Control has no client rectangle");
        w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_RECT2)(xywh, rect.data);
    });
}
extern "C" void x5_scene_destroy(x5_window *w, void *node) {
    w->symbol<GDExtensionInterfaceObjectDestroy>("object_destroy")(node);
}


extern "C" int x5_scene_object_by_id(x5_window *w, uint64_t id, void **out, x5_win_error *e) {
    *out = nullptr;
    return attempt(e, [&] {
        require(w && out && id != 0, "missing native instance ID lookup");
        *out = w->object_for_id(id);
    });
}



extern "C" int x5_scene_node_parent(x5_window *w, void *node, void **out, x5_win_error *e) {
    *out = nullptr;
    return attempt(e, [&] {
        x5_window::Value parent(*w);
        w->run(node, "get_parent", nullptr, 0, parent);
        if (w->type(parent.data) == GDEXTENSION_VARIANT_TYPE_NIL) return;
        require(w->type(parent.data) == GDEXTENSION_VARIANT_TYPE_OBJECT, "Godot parent is not an object");
        auto read = w->as_object_ptr;
        read(out, parent.data);
    });
}



extern "C" int x5_scene_check_edges(x5_window *w, const uint64_t *edges, size_t count, int64_t *failed, x5_win_error *e) {
    *failed = -1;
    return attempt(e, [&] {
        require(w && (edges || !count), "missing native hierarchy edges");
        for (size_t i = 0; i < count; ++i) {
            const uint64_t id = edges[2 * i], parent = edges[2 * i + 1];
            void *node = id ? w->object_for_id(id) : nullptr;
            if (node && parent) {
                void *actual = w->parent(node);
                if (!actual || w->object_id(actual) != parent) node = nullptr;
            }
            if (!node) {
                *failed = static_cast<int64_t>(i);
                return;
            }
        }
    });
}


extern "C" int x5_scene_theme_color(x5_window *w, void *node, const char *name, float *rgba, x5_win_error *e) {
    return attempt(e, [&] {
        require(w && node && name && rgba, "missing native theme color query");
        x5_window::Value key(*w), result(*w);
        x5_scene_arg value{};
        value.kind = X5_SCENE_TEXT;
        value.text = name;
        value.length = std::strlen(name);
        arg(*w, key, value);
        const GDExtensionConstVariantPtr args[]{key.data};
        w->run(node, "get_theme_color", args, 1, result);
        require(w->type(result.data) == GDEXTENSION_VARIANT_TYPE_COLOR, "theme color query returned another type");
        w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>("get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_COLOR)(rgba, result.data);
    });
}
