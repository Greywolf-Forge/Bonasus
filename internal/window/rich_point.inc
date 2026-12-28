extern "C" int x5_rich_tooltip_at(x5_window *w,void *label,float x,float y,
                                    char **out,size_t *length,x5_win_error *error) {
    *out=nullptr;*length=0;
    return attempt(error,[&] {
        require(label && std::isfinite(x) && std::isfinite(y),"invalid rich text point");
        x5_window::Value point(*w),value(*w);
        x5_scene_arg a{};a.kind=X5_SCENE_VEC2;a.x=x;a.y=y;arg(*w,point,a);
        const GDExtensionConstVariantPtr args[]{point.data};
        w->run(label,"get_tooltip",args,1,value);
        require(w->type(value.data)==GDEXTENSION_VARIANT_TYPE_STRING,"rich point did not return text");
        auto convert=w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>("get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_STRING);
        auto drop=w->symbol<GDExtensionInterfaceVariantGetPtrDestructor>("variant_get_ptr_destructor")(GDEXTENSION_VARIANT_TYPE_STRING);
        require(convert && drop,"missing rich point string ABI");
        alignas(void*) std::byte raw[sizeof(void*)]{};
        convert(raw,value.data);
        std::unique_ptr<void,decltype(drop)> hold(raw,drop);
        auto utf8=w->symbol<GDExtensionInterfaceStringToUtf8Chars>("string_to_utf8_chars");
        const auto count=utf8(raw,nullptr,0);
        require(count>=0 && count<=1024,"rich point metadata outside bounded domain");
        if(!count)return;
        std::unique_ptr<char,decltype(&std::free)> bytes(static_cast<char*>(std::malloc(static_cast<size_t>(count))),std::free);
        if(!bytes)throw std::bad_alloc();
        require(utf8(raw,bytes.get(),count)==count,"incomplete rich point metadata");
        *length=static_cast<size_t>(count);*out=bytes.release();
    });
}

#include "rich_geometry.h"
extern "C" int x5_rich_line_read(x5_window *w, uint64_t label_id, int64_t line,
                                  x5_rich_line_geometry *out, x5_win_error *error) {
    return attempt(error,[&] {
        require(label_id && out && line >= 0,"invalid rich line geometry request");
        auto resolve=[&]() {
            auto object=w->symbol<GDExtensionInterfaceObjectGetInstanceFromId>("object_get_instance_from_id")(label_id);
            require(object,"rich formatter retired during geometry query");return object;
        };
        x5_window::Value ordinal(*w),range(*w);
        x5_scene_arg a{};a.kind=X5_SCENE_INT;a.number=line;arg(*w,ordinal,a);
        const GDExtensionConstVariantPtr args[]{ordinal.data};
        w->run(resolve(),"get_line_range",args,1,range);resolve();
        require(w->type(range.data)==GDEXTENSION_VARIANT_TYPE_VECTOR2I,"rich line range is not Vector2i");
        auto convert=w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>("get_variant_to_type_constructor");
        int32_t bounds[2]{};
        convert(GDEXTENSION_VARIANT_TYPE_VECTOR2I)(bounds,range.data);
        x5_rich_line_geometry result{};result.start=bounds[0];result.end=bounds[1];
        auto real=[&](const char *method) {
            x5_window::Value value(*w);w->run(resolve(),method,args,1,value);resolve();
            require(w->type(value.data)==GDEXTENSION_VARIANT_TYPE_FLOAT,"rich line metric is not a float");
            double number{};convert(GDEXTENSION_VARIANT_TYPE_FLOAT)(&number,value.data);
            require(std::isfinite(number),"nonfinite rich line metric");return number;
        };
        auto integer=[&](const char *method) {
            x5_window::Value value(*w);w->run(resolve(),method,args,1,value);resolve();
            require(w->type(value.data)==GDEXTENSION_VARIANT_TYPE_INT,"rich line metric is not an integer");
            int64_t number{};convert(GDEXTENSION_VARIANT_TYPE_INT)(&number,value.data);
            require(number >= 0 && number <= INT32_MAX,"rich line metric outside source coordinates");
            return static_cast<double>(number);
        };
        result.offset=real("get_line_offset");
        result.height=integer("get_line_height");
        result.width=integer("get_line_width");
        *out=result;
    });
}
