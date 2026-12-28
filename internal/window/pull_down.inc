#include "pull_down.h"
extern "C" int x5_combo_open(x5_window* w,void* menu,void* anchor,x5_win_error* e){
    return attempt(e,[&]{
        x5_window::Value origin(*w),extent(*w),bounds(*w),result(*w);
        w->run(anchor,"get_screen_position",nullptr,0,origin);
        w->run(anchor,"get_global_rect",nullptr,0,extent);
        require(w->type(origin.data)==GDEXTENSION_VARIANT_TYPE_VECTOR2 && w->type(extent.data)==GDEXTENSION_VARIANT_TYPE_RECT2,"combo has no mapped rectangle");
        const auto read=w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>("get_variant_to_type_constructor");
        float pos[2],rect[4];read(GDEXTENSION_VARIANT_TYPE_VECTOR2)(pos,origin.data);read(GDEXTENSION_VARIANT_TYPE_RECT2)(rect,extent.data);
        int32_t target[4]{static_cast<int32_t>(pos[0]),static_cast<int32_t>(pos[1]+rect[3]),static_cast<int32_t>(rect[2]),0};
        const auto make=w->symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>("get_variant_from_type_constructor");
        make(GDEXTENSION_VARIANT_TYPE_RECT2I)(bounds.data,target);bounds.live=true;
        const GDExtensionConstVariantPtr args[]{bounds.data};
        w->run(menu,"popup",args,1,result);
    });
}
