#include "file_tree.h"

namespace {
struct FileTreeBinding { x5_window *window; void *tree; uintptr_t token; int kind; };

void file_tree_signal(void *opaque,const GDExtensionConstVariantPtr *args,GDExtensionInt count,
                      GDExtensionVariantPtr,GDExtensionCallError *error) noexcept {
    auto &b=*static_cast<FileTreeBinding *>(opaque);
    auto &w=*b.window;
    error->error=GDEXTENSION_CALL_ERROR_INVALID_ARGUMENT;
    try {
        void *item=nullptr;
        bool collapsed=false;
        if(b.kind==2) {
            if(count!=1 || w.type(args[0])!=GDEXTENSION_VARIANT_TYPE_OBJECT)return;
            auto read=w.symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
                "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_OBJECT);
            read(&item,const_cast<void *>(args[0]));
            if(!item)return;
            x5_window::Value value(w);
            w.run(item,"is_collapsed",nullptr,0,value);
            collapsed=w.boolean(value.data)!=0;
        } else {
            if(count!=0)return;
            x5_window::Value value(w);
            w.run(b.tree,"get_selected",nullptr,0,value);
            if(w.type(value.data)==GDEXTENSION_VARIANT_TYPE_OBJECT) {
                auto read=w.symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
                    "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_OBJECT);
                read(&item,value.data);
            }
        }
        if(item)x5_go_tree_signal(b.token,b.kind,item,collapsed);
        error->error=GDEXTENSION_CALL_OK;
    } catch(...) {}
}
}

extern "C" int x5_file_tree_item(x5_window *w,void *tree,void *parent,void **out,x5_win_error *e) {
    return attempt(e,[&] {
        x5_window::Value result(*w);
        if(parent) {
            x5_window::Value value(*w);
            x5_scene_arg a{};a.kind=X5_SCENE_NODE;a.node=parent;arg(*w,value,a);
            const GDExtensionConstVariantPtr av[]{value.data};
            w->run(tree,"create_item",av,1,result);
        } else w->run(tree,"create_item",nullptr,0,result);
        *out=as_object(*w,result);
    });
}
extern "C" int x5_file_tree_bind(x5_window *w,void *tree,const char *sig,uintptr_t token,int kind,x5_win_error *e) {
    return attempt(e,[&]{connect_signal(*w,tree,sig,FileTreeBinding{w,tree,token,kind},file_tree_signal);});
}
extern "C" int x5_file_tree_icon(x5_window *w,void *item,x5_texture *icon,x5_win_error *e) {
    return attempt(e,[&]{
        x5_window::Value col(*w),out(*w);
        x5_scene_arg a{}; a.kind=X5_SCENE_INT; arg(*w,col,a);
        const GDExtensionConstVariantPtr args[]{col.data,icon->object.data};
        w->run(item,"set_icon",args,2,out);
    });
}
extern "C" int x5_file_tree_empty_panel(x5_window *w,void *tree,x5_win_error *e) {
    return attempt(e,[&]{
        x5_window::Value empty(*w);
        instantiate_resource(*w,"StyleBoxEmpty",empty);
        for(const auto *name:{"panel","focus","selected","selected_focus","hovered","hovered_selected",
                              "hovered_selected_focus","cursor","cursor_unfocused"}) {
            x5_window::Value slot(*w),result(*w);
            x5_scene_arg a{}; a.kind=X5_SCENE_TEXT; a.text=name; a.length=std::strlen(name); arg(*w,slot,a);
            const GDExtensionConstVariantPtr args[]{slot.data,empty.data};
            w->run(tree,"add_theme_stylebox_override",args,2,result);
        }
    });
}


extern "C" int x5_file_tree_row(x5_window *w,void *tree,void *want,float *rectangle,int *selected,x5_win_error *e) {
    return attempt(e,[&] {
        *selected=0;
        x5_window::Value item(*w),area(*w);
        if(want){
            x5_scene_arg a{};a.kind=X5_SCENE_NODE;a.node=want;arg(*w,item,a);
        } else w->run(tree,"get_selected",nullptr,0,item);
        if(w->type(item.data)!=GDEXTENSION_VARIANT_TYPE_OBJECT)return;
        auto get=w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>("get_variant_to_type_constructor");
        void *ptr=nullptr; get(GDEXTENSION_VARIANT_TYPE_OBJECT)(&ptr,item.data);
        if(!ptr)return;
        const GDExtensionConstVariantPtr args[]{item.data};
        w->run(tree,"get_item_area_rect",args,1,area);
        require(w->type(area.data)==GDEXTENSION_VARIANT_TYPE_RECT2,"Tree row has no rectangle");
        get(GDEXTENSION_VARIANT_TYPE_RECT2)(rectangle,area.data);
        *selected=1;
    });
}
