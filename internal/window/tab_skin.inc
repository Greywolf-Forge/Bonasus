#include "tab_skin.h"

extern "C" int x5_tab_empty_style(x5_window *w,void *node,const char *name,const int *m,x5_win_error *e) {
    return attempt(e,[&]{
        x5_window::Value empty(*w);
        instantiate_resource(*w,"StyleBoxEmpty",empty);
        for(int side=0;side<4;++side) {
            x5_window::Value index(*w),margin(*w),out(*w);
            x5_scene_arg a{};a.kind=X5_SCENE_INT;a.number=side;arg(*w,index,a);
            a.kind=X5_SCENE_REAL;a.real=m[side];arg(*w,margin,a);
            const GDExtensionConstVariantPtr args[]{index.data,margin.data};
            w->run(as_object(*w,empty),"set_content_margin",args,2,out);
        }
        x5_window::Value slot(*w),out(*w);
        x5_scene_arg a{};a.kind=X5_SCENE_TEXT;a.text=name;a.length=std::strlen(name);arg(*w,slot,a);
        const GDExtensionConstVariantPtr args[]{slot.data,empty.data};
        w->run(node,"add_theme_stylebox_override",args,2,out);
    });
}
extern "C" int x5_tab_minimum_height(x5_window *w,void *node,float *height,x5_win_error *e) {
    return attempt(e,[&]{
        x5_window::Value v(*w);w->run(node,"get_minimum_size",nullptr,0,v);
        require(w->type(v.data)==GDEXTENSION_VARIANT_TYPE_VECTOR2,"invalid TabBar minimum");
        auto get=w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>("get_variant_to_type_constructor");
        float size[2];get(GDEXTENSION_VARIANT_TYPE_VECTOR2)(size,v.data);*height=size[1];
    });
}
