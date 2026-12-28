struct x5_texture {
    x5_window::Value object;
    int32_t observed_image_format = -1;


    const uint64_t serial;
    explicit x5_texture(x5_window &w) : object(w),serial(++w.texture_serial) {}
};
struct x5_shader {
  x5_window::Value ref;
  explicit x5_shader(x5_window &w) : ref(w) {}
};
namespace {
void instantiate_resource(x5_window &w, const char *cls, x5_window::Value &result) {
    x5_window::Value name(w);
    x5_scene_arg a{};
    a.kind = X5_SCENE_TEXT;
    a.text = cls;
    a.length = std::strlen(cls);
    arg(w, name, a);
    const GDExtensionConstVariantPtr args[]{name.data};
    w.run(w.service("ClassDB"), "instantiate", args, 1, result);
    as_object(w, result);
}
int64_t int_result(x5_window &w, x5_window::Value &v) {
    require(w.type(v.data) == GDEXTENSION_VARIANT_TYPE_INT, "expected Godot integer");
    int64_t result = 0;
    w.as_int(&result, v.data);
    return result;
}
void copy_packed(x5_window &w, const uint8_t *data, size_t n, x5_window::Value &bytes) {
    require(data && n && n <= size_t(INT64_MAX), "invalid packed byte input");
    GDExtensionCallError e{};
    w.symbol<GDExtensionInterfaceVariantConstruct>("variant_construct")(
        GDEXTENSION_VARIANT_TYPE_PACKED_BYTE_ARRAY, bytes.data, nullptr, 0, &e);
    bytes.live = true;
    require(e.error == GDEXTENSION_CALL_OK, "cannot construct PackedByteArray");
    x5_window::Value size(w), status(w);
    int64_t count = static_cast<int64_t>(n);
    w.integer(size.data, &count);
    size.live = true;
    const GDExtensionConstVariantPtr args[]{size.data};
    x5_window::Name method(w, "resize");
    w.call(bytes.data, method.data, args, 1, status.data, &e);
    status.live = true;
    require(e.error == GDEXTENSION_CALL_OK && int_result(w, status) == 0,
            "cannot resize packed texture bytes");
    auto get = w.symbol<GDExtensionInterfaceVariantGetPtrInternalGetter>(
        "variant_get_ptr_internal_getter")(GDEXTENSION_VARIANT_TYPE_PACKED_BYTE_ARRAY);
    require(get, "cannot access packed byte array");
    auto index =
        w.symbol<GDExtensionInterfacePackedByteArrayOperatorIndex>("packed_byte_array_operator_index");
    auto *target = index(get(bytes.data), 0);
    require(target, "missing packed storage");
    std::memcpy(target, data, n);
}
void set_image_data(x5_window &w, x5_window::Value &image, const uint8_t *data, size_t count,
                    uint32_t width, uint32_t height, int32_t format, bool mipmaps) {
    x5_window::Value bytes(w), width_value(w), height_value(w), format_value(w), mips_value(w), decoded(w);
    copy_packed(w, data, count, bytes);
    auto number = [&](x5_window::Value &v, int64_t n) {
        w.integer(v.data, &n);
        v.live = true;
    };
    number(width_value, width);
    number(height_value, height);
    number(format_value, format);
    x5_scene_arg mips{};
    mips.kind = X5_SCENE_BOOL;
    mips.number = mipmaps;
    arg(w, mips_value, mips);
    const GDExtensionConstVariantPtr input[]{width_value.data, height_value.data, mips_value.data,
                                             format_value.data, bytes.data};
    w.run(as_object(w, image), "set_data", input, 5, decoded);
}
}

extern "C" x5_texture *x5_texture_dds(x5_window *w, const uint8_t *data, size_t count, uint32_t width,
                                      uint32_t height, int32_t format, int32_t mipmaps,
                                      x5_win_error *failure) {
    std::unique_ptr<x5_texture> texture;
    const auto ok = attempt(failure, [&] {
        x5_window::Value image(*w), iw(*w), ih(*w), actual_format(*w);
        instantiate_resource(*w, "Image", image);
        set_image_data(*w, image, data, count, width, height, format, mipmaps != 0);
        auto *ptr = as_object(*w, image);
        w->run(ptr, "get_width", nullptr, 0, iw);
        w->run(ptr, "get_height", nullptr, 0, ih);
        require(int_result(*w, iw) == width && int_result(*w, ih) == height,
                "Godot DDS dimensions differ from source");
        w->run(ptr, "get_format", nullptr, 0, actual_format);
        const auto observed_format = int_result(*w, actual_format);
        require(observed_format >= 0 && observed_format <= INT32_MAX, "invalid native Image format");
        texture = std::make_unique<x5_texture>(*w);
        instantiate_resource(*w, "ImageTexture", texture->object);
        const GDExtensionConstVariantPtr im[]{image.data};
        x5_window::Value applied(*w);
        w->run(as_object(*w, texture->object), "set_image", im, 1, applied);



        texture->observed_image_format = static_cast<int32_t>(observed_format);
    });
    return ok ? texture.release() : nullptr;
}
extern "C" int x5_texture_info(x5_window *w,x5_texture *texture,uint32_t *width,uint32_t *height,int32_t *format,x5_win_error *failure) {
    return attempt(failure,[&] {
        require(texture && &texture->object.owner==w && width && height && format,"missing or foreign source texture");
        auto *object=as_object(*w,texture->object);
        x5_window::Value iw(*w),ih(*w);
        w->run(object,"get_width",nullptr,0,iw);
        w->run(object,"get_height",nullptr,0,ih);
        const auto x=int_result(*w,iw),y=int_result(*w,ih);
        const int64_t v=texture->observed_image_format;
        require(x>0 && y>0 && x<=UINT32_MAX && y<=UINT32_MAX && v>=0 && v<=INT32_MAX,"invalid native source texture metadata");
        *width=static_cast<uint32_t>(x); *height=static_cast<uint32_t>(y); *format=static_cast<int32_t>(v);
    });
}


extern "C" int x5_texture_object_id(x5_window *w,x5_texture *texture,uint64_t *object_id,x5_win_error *failure) {
    return attempt(failure,[&] {
        require(w && texture && &texture->object.owner==w && object_id,"missing or foreign source texture identity");
        x5_window::Value identity(*w);
        w->run(as_object(*w,texture->object),"get_instance_id",nullptr,0,identity);
        const auto id=int_result(*w,identity);
        require(id!=0,"source texture has an invalid Object instance ID");
        *object_id=static_cast<uint64_t>(id);
    });
}
extern "C" int x5_texture_update(x5_window *w,x5_texture *texture,const uint8_t *data,size_t count,uint32_t width,uint32_t height,int32_t format,int32_t mipmaps,x5_win_error *failure) {
    return attempt(failure,[&] {
        require(texture && &texture->object.owner==w,"missing or foreign source texture update");
        auto *object=as_object(*w,texture->object);
        x5_window::Value iw(*w),ih(*w);
        w->run(object,"get_width",nullptr,0,iw);
        w->run(object,"get_height",nullptr,0,ih);
        require(int_result(*w,iw)==width && int_result(*w,ih)==height && texture->observed_image_format==format,"source texture update changes native layout");
        x5_window::Value image(*w),applied(*w);
        instantiate_resource(*w,"Image",image);
        set_image_data(*w,image,data,count,width,height,format,mipmaps!=0);
        const GDExtensionConstVariantPtr input[]{image.data};
        w->run(object,"update",input,1,applied);
        require(as_object(*w,texture->object)==object,"source texture update replaced its resource");
    });
}

extern "C" int x5_texture_bind(x5_window *w, void *control, x5_texture *texture,
                               x5_win_error *failure) {
    return attempt(failure, [&] {
        const GDExtensionConstVariantPtr args[]{texture->object.data};
        x5_window::Value out(*w), bound(*w);
        w->run(control, "set_texture", args, 1, out);
        w->run(control, "get_texture", nullptr, 0, bound);
        require(as_object(*w, bound) == as_object(*w, texture->object),
                "TextureRect did not retain source texture");
    });
}
extern "C" int x5_theme_icon(x5_window *w, void *control, const char *name, x5_texture *texture, x5_win_error *failure) {
    return attempt(failure, [&] {
        x5_window::Value field(*w), result(*w), actual(*w);
        x5_scene_arg a{};
        a.kind = X5_SCENE_TEXT;
        a.text = name;
        a.length = std::strlen(name);
        arg(*w, field, a);
        const GDExtensionConstVariantPtr args[]{field.data, texture->object.data};
        w->run(control, "add_theme_icon_override", args, 2, result);
        w->run(control, "get_theme_icon", args, 1, actual);
        require(as_object(*w, actual) == as_object(*w, texture->object), "native control lost its theme icon");
    });
}
extern "C" int x5_texture_region(x5_window *w,void *control,x5_texture *texture,
                                  int x,int y,int width,int height,x5_win_error *failure) {
    return attempt(failure,[&]{
        x5_window::Value atlas(*w),rect(*w),out(*w),assigned(*w),bound(*w);
        instantiate_resource(*w,"AtlasTexture",atlas);
        const GDExtensionConstVariantPtr src[]{texture->object.data};
        w->run(as_object(*w,atlas),"set_atlas",src,1,out);
        float box[]{float(x),float(y),float(width),float(height)};
        auto construct=w->symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>(
            "get_variant_from_type_constructor")(GDEXTENSION_VARIANT_TYPE_RECT2);
        construct(rect.data,box);rect.live=true;
        const GDExtensionConstVariantPtr region[]{rect.data};
        x5_window::Value updated(*w);
        w->run(as_object(*w,atlas),"set_region",region,1,updated);
        const GDExtensionConstVariantPtr arg[]{atlas.data};
        w->run(control,"set_texture",arg,1,assigned);
        w->run(control,"get_texture",nullptr,0,bound);
        require(as_object(*w,bound)==as_object(*w,atlas),"TextureRect lost the atlas region");
    });
}
extern "C" void x5_texture_drop(x5_texture *texture) { delete texture; }

extern "C" int x5_panel_patch(x5_window* w,void* node,x5_texture* tex,int x,int y,
        int width,int height,x5_shader* shader,x5_win_error* e) {
    return attempt(e,[&]{
        require(!shader || &shader->ref.owner==w,"foreign GFC shader");
        x5_window::Value v(*w),assigned(*w),region(*w);
        const GDExtensionConstVariantPtr texture[]{tex->object.data};
        w->run(node,"set_texture",texture,1,assigned);
        float box[]{float(x),float(y),float(width),float(height)};
        w->symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>("get_variant_from_type_constructor")(
            GDEXTENSION_VARIANT_TYPE_RECT2)(v.data,box);
        v.live=true;
        const GDExtensionConstVariantPtr rect[]{v.data};
        w->run(node,"set_region_rect",rect,1,region);
        if(!shader)return;
        x5_window::Value material(*w),s2(*w),s3(*w);
        instantiate_resource(*w,"ShaderMaterial",material);
        const GDExtensionConstVariantPtr sh[]{shader->ref.data},mat[]{material.data};
        w->run(as_object(*w,material),"set_shader",sh,1,s2);
        w->run(node,"set_material",mat,1,s3);
    });
}


extern "C" int x5_panel_factor(x5_window* w,void* node,const float rgba[4],x5_win_error* e) {
    return attempt(e,[&]{
        x5_window::Value material(*w),key(*w),value(*w),result(*w);
        w->run(node,"get_material",nullptr,0,material);
        x5_scene_arg name{};name.kind=X5_SCENE_TEXT;name.text="source_factor";name.length=13;
        arg(*w,key,name);
        w->symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>("get_variant_from_type_constructor")(
            GDEXTENSION_VARIANT_TYPE_VECTOR4)(value.data,const_cast<float*>(rgba));
        value.live=true;
        const GDExtensionConstVariantPtr args[]{key.data,value.data};
        w->run(as_object(*w,material),"set_shader_parameter",args,2,result);
    });
}

extern "C" int x5_canvas_blend(x5_window *w, void *canvas, int mode, x5_win_error *e) {
    return attempt(e, [&] {
        x5_window::Value material(*w), value(*w), updated(*w), bound(*w);
        instantiate_resource(*w, "CanvasItemMaterial", material);
        int64_t number = mode;
        w->integer(value.data, &number);
        value.live = true;
        const GDExtensionConstVariantPtr blend[]{value.data}, mat[]{material.data};
        w->run(as_object(*w, material), "set_blend_mode", blend, 1, updated);
        w->run(canvas, "set_material", mat, 1, bound);
    });
}

static int control_content_box(x5_window* w, void* button, const int32_t margins[4], std::initializer_list<const char*> keys, x5_win_error* e) {
    return attempt(e,[&]{
        x5_window::Value empty(*w);
        instantiate_resource(*w,"StyleBoxEmpty",empty);
        if (margins) {
            for (int index = 0; index < 4; ++index) {
                x5_window::Value side(*w), length(*w), result(*w);
                x5_scene_arg a{}, b{};
                a.kind = X5_SCENE_INT;
                a.number = index;
                b.kind = X5_SCENE_REAL;
                b.real = margins[index];
                arg(*w, side, a);
                arg(*w, length, b);
                const GDExtensionConstVariantPtr args[]{side.data, length.data};
                w->run(as_object(*w, empty), "set_content_margin", args, 2, result);
            }
        }
        for(const char* key:keys){
            x5_window::Value field(*w),status(*w);
            x5_scene_arg a{};a.kind=X5_SCENE_TEXT;a.text=key;a.length=std::strlen(key);
            arg(*w,field,a);
            const GDExtensionConstVariantPtr args[]{field.data,empty.data};
            w->run(button,"add_theme_stylebox_override",args,2,status);
        }
    });
}
extern "C" int x5_button_content_box(x5_window* w, void* n, const int32_t margins[4], x5_win_error* e) {
    return control_content_box(w,n,margins,{"normal","pressed","hover","hover_pressed","disabled","focus"},e);
}
extern "C" int x5_edit_content_box(x5_window* w, void* n, const int32_t margins[4], x5_win_error* e) {
    return control_content_box(w,n,margins,{"normal","read_only","focus"},e);
}
extern "C" int x5_blank_button(x5_window* w, void* button, x5_win_error* e) {
    return x5_button_content_box(w, button, nullptr, e);
}
extern "C" int x5_button_window_focus(x5_window* w,void* node,int* active,x5_win_error* e){
    return attempt(e,[&]{
        x5_window::Value window(*w),status(*w);
        w->run(node,"get_window",nullptr,0,window);
        w->run(as_object(*w,window),"has_focus",nullptr,0,status);
        *active=w->boolean(status.data)!=0;
    });
}

extern "C" int x5_rich_image(x5_window* w,void* label,void* source,int size,x5_win_error* e){
    return attempt(e,[&] {
        x5_window::Value texture(*w), extent(*w), result(*w);
        w->run(source,"get_texture",nullptr,0,texture);
        require(w->type(texture.data)==GDEXTENSION_VARIANT_TYPE_OBJECT,"inline image has no bound texture");
        int64_t side=size;
        w->integer(extent.data,&side);extent.live=true;
        const GDExtensionConstVariantPtr args[]{texture.data,extent.data,extent.data};
        w->run(label,"add_image",args,3,result);
    });
}

extern "C" int x5_button_new_group(x5_window *w,void *button,x5_win_error *e) {
    return attempt(e,[&]{
        x5_window::Value group(*w), installed(*w);
        instantiate_resource(*w,"ButtonGroup",group);
        const GDExtensionConstVariantPtr args[]{group.data};
        w->run(button,"set_button_group",args,1,installed);
    });
}



extern "C" int x5_popup_stylebox(x5_window *w, void *popup, const char *name,
        x5_texture *texture, const int32_t region[4], const int32_t content[4],
        const int32_t texture_margins[4], const float rgba[4], void **object,
        x5_win_error *e) {
    return attempt(e, [&] {
        x5_window::Value style(*w);
        instantiate_resource(*w, texture ? "StyleBoxTexture" : "StyleBoxEmpty", style);
        void *node = as_object(*w, style);
        for (int i = 0; i < 4; ++i) {
            x5_window::Value side(*w), length(*w), result(*w);
            x5_scene_arg a{}, b{};
            a.kind = X5_SCENE_INT; a.number = i;
            b.kind = X5_SCENE_REAL; b.real = content[i];
            arg(*w, side, a); arg(*w, length, b);
            const GDExtensionConstVariantPtr args[]{side.data, length.data};
            w->run(node, "set_content_margin", args, 2, result);
        }
        if (texture) {
            x5_window::Value attached(*w), rect(*w), placed(*w), tint(*w), tinted(*w);
            const GDExtensionConstVariantPtr image[]{texture->object.data};
            w->run(node, "set_texture", image, 1, attached);
            float box[]{float(region[0]), float(region[1]), float(region[2]), float(region[3])};
            w->symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>("get_variant_from_type_constructor")(
                GDEXTENSION_VARIANT_TYPE_RECT2)(rect.data, box);
            rect.live = true;
            const GDExtensionConstVariantPtr area[]{rect.data};
            w->run(node, "set_region_rect", area, 1, placed);
            w->color(tint.data, const_cast<float*>(rgba)); tint.live = true;
            const GDExtensionConstVariantPtr color[]{tint.data};
            w->run(node, "set_modulate", color, 1, tinted);
            for (int i = 0; i < 4; ++i) {
                x5_window::Value side(*w), margin(*w), result(*w);
                x5_scene_arg a{}, b{};
                a.kind = X5_SCENE_INT; a.number = i;
                b.kind = X5_SCENE_REAL; b.real = texture_margins[i];
                arg(*w, side, a); arg(*w, margin, b);
                const GDExtensionConstVariantPtr args[]{side.data, margin.data};
                w->run(node, "set_texture_margin", args, 2, result);
            }


        }
        x5_window::Value key(*w), result(*w), actual(*w);
        x5_scene_arg field{}; field.kind = X5_SCENE_TEXT;
        field.text = name; field.length = std::strlen(name);
        arg(*w, key, field);
        const GDExtensionConstVariantPtr args[]{key.data, style.data}, get[]{key.data};
        w->run(popup, "add_theme_stylebox_override", args, 2, result);
        w->run(popup, "get_theme_stylebox", get, 1, actual);
        require(as_object(*w, actual) == node, "PopupMenu lost its source StyleBox");
        *object = node;
    });
}
extern "C" int x5_popup_stylebox_is(x5_window *w, void *popup, const char *name,
        void *expected, int *matches, x5_win_error *e) {
    return attempt(e, [&] {
        x5_window::Value key(*w), actual(*w);
        x5_scene_arg field{}; field.kind = X5_SCENE_TEXT;
        field.text = name; field.length = std::strlen(name);
        arg(*w, key, field);
        const GDExtensionConstVariantPtr get[]{key.data};
        w->run(popup, "get_theme_stylebox", get, 1, actual);
        *matches = as_object(*w, actual) == expected;
    });
}
extern "C" int x5_popup_item_has_icon(x5_window *w, void *popup, int64_t index,
        int *present, x5_win_error *e) {
    return attempt(e, [&] {
        x5_window::Value ordinal(*w), icon(*w);
        x5_scene_arg value{}; value.kind = X5_SCENE_INT; value.number = index;
        arg(*w, ordinal, value);
        const GDExtensionConstVariantPtr args[]{ordinal.data};
        w->run(popup, "get_item_icon", args, 1, icon);
        *present = 0;
        if (w->type(icon.data) == GDEXTENSION_VARIANT_TYPE_NIL) return;
        require(w->type(icon.data) == GDEXTENSION_VARIANT_TYPE_OBJECT,
                "PopupMenu item icon is not an object");
        void *object = nullptr;
        w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
                "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_OBJECT)(&object, icon.data);
        *present = object != nullptr;
    });
}



extern "C" int x5_texture_create_empty(x5_window *w, uint32_t width, uint32_t height,
        int32_t format, int render_target, x5_texture **out, x5_win_error *error) {
    if (out) *out = nullptr;
    return attempt(error, [&] {
        require(w && out && width && height && width <= INT32_MAX && height <= INT32_MAX,
                "invalid empty texture allocation arguments");
        x5_window::Value factory(*w), width_value(*w), height_value(*w), format_value(*w),
            target_value(*w), actual_format(*w), actual_width(*w), actual_height(*w);
        instantiate_resource(*w, "ImageTexture", factory);
        auto number = [&](x5_window::Value &value, int64_t n) {
            w->integer(value.data, &n); value.live = true;
        };
        number(width_value, width); number(height_value, height); number(format_value, format);
        x5_scene_arg target{}; target.kind = X5_SCENE_BOOL; target.number = render_target != 0;
        arg(*w, target_value, target);
        const GDExtensionConstVariantPtr args[]{width_value.data, height_value.data,
            format_value.data, target_value.data};
        auto texture = std::make_unique<x5_texture>(*w);
        w->run(as_object(*w, factory), "create_empty", args, 4, texture->object);
        if (w->type(texture->object.data) == GDEXTENSION_VARIANT_TYPE_NIL) return;
        require(w->type(texture->object.data) == GDEXTENSION_VARIANT_TYPE_OBJECT, "empty texture result is not an object");
        void *object = nullptr;
        w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>("get_variant_to_type_constructor")
            (GDEXTENSION_VARIANT_TYPE_OBJECT)(&object, texture->object.data);
        if (!object) return;

        *out = texture.release();
        w->run(object, "get_format", nullptr, 0, actual_format);
        (*out)->observed_image_format = static_cast<int32_t>(int_result(*w, actual_format));
        w->run(object, "get_width", nullptr, 0, actual_width);
        w->run(object, "get_height", nullptr, 0, actual_height);
        require((*out)->observed_image_format == format && int_result(*w, actual_width) == width &&
                int_result(*w, actual_height) == height, "empty texture physical allocation changed format/extent");
    });
}
