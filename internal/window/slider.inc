#include "slider.h"
#include <cstdio>
#include <cstdlib>
#include <cmath>
namespace {

bool control_input_trace_enabled() noexcept {
    static const bool enabled=[] {
        const char *v=std::getenv("X5_TRACE_GFC_INPUT");
        return v && v[0]=='1' && v[1]=='\0';
    }();
    return enabled;
}
struct ControlReceiver {x5_window *window; void *node; uintptr_t token; bool global; bool local_motion{};};
void slider_input(void *opaque, const GDExtensionConstVariantPtr *args, GDExtensionInt count,
                  GDExtensionVariantPtr, GDExtensionCallError *error) noexcept {
    error->error=GDEXTENSION_CALL_ERROR_INVALID_ARGUMENT;
    try {
        auto &b=*static_cast<ControlReceiver*>(opaque);
        auto &w=*b.window;
        require(count==1 && w.type(args[0])==GDEXTENSION_VARIANT_TYPE_OBJECT,"expected Godot input event");
        const auto get=w.symbol<GDExtensionInterfaceGetVariantToTypeConstructor>("get_variant_to_type_constructor");
        void *ev=nullptr;
        get(GDEXTENSION_VARIANT_TYPE_OBJECT)(&ev,const_cast<void*>(args[0]));
        require(ev,"missing slider event");
        auto is=[&](const char *type) {
            x5_window::Value name(w), result(w);
            x5_scene_arg a{}; a.kind=X5_SCENE_TEXT; a.text=type; a.length=std::strlen(type);
            arg(w,name,a);
            const GDExtensionConstVariantPtr p[]{name.data};
            w.run(ev,"is_class",p,1,result);
            return w.boolean(result.data)!=0;
        };
        auto bit=[&](const char *name) {
            x5_window::Value v(w);w.run(ev,name,nullptr,0,v);
            require(w.type(v.data)==GDEXTENSION_VARIANT_TYPE_BOOL,"invalid control input modifier");
            return w.boolean(v.data)!=0;
        };
        auto modifiers=[&] {
            return (bit("is_alt_pressed")?1:0)|(bit("is_ctrl_pressed")?2:0)|(bit("is_shift_pressed")?4:0);
        };
        int consumed=0,op=0;
        bool trace_left=false,trace_down=false;
        if(is("InputEventKey")) {
            x5_window::Value code(w),location(w);
            w.run(ev,"get_physical_keycode",nullptr,0,code);
            w.run(ev,"get_location",nullptr,0,location);
            if(b.global) {
                consumed=x5_go_control_key(b.token,int_result(w,code),int_result(w,location),bit("is_pressed"),bit("is_echo"),modifiers());
            } else consumed=x5_go_control_pointer(b.token,b.node,5,0,0,modifiers(),int_result(w,code),int_result(w,location),bit("is_pressed"),bit("is_echo"));
        } else {
            if(is("InputEventMouseButton")) {
                x5_window::Value index(w);w.run(ev,"get_button_index",nullptr,0,index);
                auto button=int_result(w,index);
                if(button==1) {
                    const bool down=bit("is_pressed");
                    if(!b.global)op=down?1:4;
                    else op=down?X5_LEFT_DOWN:X5_LEFT_UP;
                    if(control_input_trace_enabled()) {
                        trace_left=true;trace_down=down;
                        float position[2]{};
                        bool position_known=false;

                        try {
                            x5_window::Value xy(w);
                            w.run(ev,b.global?"get_position":"get_global_position",nullptr,0,xy);
                            require(w.type(xy.data)==GDEXTENSION_VARIANT_TYPE_VECTOR2,"invalid trace input location");
                            get(GDEXTENSION_VARIANT_TYPE_VECTOR2)(position,xy.data);
                            require(std::isfinite(position[0]) && std::isfinite(position[1]),"nonfinite trace input location");
                            position_known=true;
                        } catch (...) {
                            position[0]=0;position[1]=0;
                        }
                        std::fprintf(stderr,"X5_GFC_INPUT {\"Owner\":\"Window.C\",\"Boundary\":\"mouse-button\",\"NativeObject\":\"%p\",\"EventObject\":\"%p\",\"Phase\":\"%s\",\"Global\":%s,\"Button\":1,\"Pressed\":%s,\"Op\":%d,\"CoordinatesKnown\":%s,\"X\":%.9g,\"Y\":%.9g}\n",
                            b.node,ev,b.global?"global-node-input-before-gui":"local-gui-input",b.global?"true":"false",down?"true":"false",op,
                            position_known?"true":"false",double(position[0]),double(position[1]));
                    }
                } else if(button==2) {
                    const bool down=bit("is_pressed");
                    if(b.global)op=down?X5_RIGHT_DOWN:X5_RIGHT_UP;
                    else if(down)op=7;
                } else if(b.global && button==3) {
                    op=bit("is_pressed")?X5_MIDDLE_DOWN:X5_MIDDLE_UP;
                } else if(b.global && (button==4 || button==5) && bit("is_pressed")) {
                    op=button==4?X5_WHEEL_UP:X5_WHEEL_DOWN;
                }
            } else if((b.global || b.local_motion) && is("InputEventMouseMotion"))op=X5_MOUSE_MOVE;

            if(b.global && !op)consumed=x5_go_control_pointer(b.token,b.node,X5_INPUT_BOUNDARY,0,0,0,0,0,0,0);
            if(op) {
                x5_window::Value xy(w);
                w.run(ev,b.global?"get_position":"get_global_position",nullptr,0,xy);
                require(w.type(xy.data)==GDEXTENSION_VARIANT_TYPE_VECTOR2,"invalid control input location");
                float p[2];get(GDEXTENSION_VARIANT_TYPE_VECTOR2)(p,xy.data);
                const int flags=(op==1 || op==X5_LEFT_UP || op==4 || op>=X5_RIGHT_UP)?modifiers():0;
                consumed=x5_go_control_pointer(b.token,b.node,op,p[0],p[1],flags,0,0,0,0);
            }
        }
        if(trace_left)
            std::fprintf(stderr,"X5_GFC_INPUT {\"Owner\":\"Window.C\",\"Boundary\":\"callback-result\",\"NativeObject\":\"%p\",\"EventObject\":\"%p\",\"Global\":%s,\"Pressed\":%s,\"Consumed\":%d,\"ViewportHandled\":\"UNKNOWN\"}\n",
                b.node,ev,b.global?"true":"false",trace_down?"true":"false",consumed);
        if(consumed) {
            x5_window::Value viewport(w),handled(w);
            w.run(b.node,"get_viewport",nullptr,0,viewport);
            w.run(as_object(w,viewport),"set_input_as_handled",nullptr,0,handled);
            if(trace_left)
                std::fprintf(stderr,"X5_GFC_INPUT {\"Owner\":\"Window.C\",\"Boundary\":\"adapter-set-handled-return\",\"NativeObject\":\"%p\",\"EventObject\":\"%p\",\"Global\":%s,\"Pressed\":%s,\"Consumed\":%d,\"HandledSetterReturned\":true,\"ViewportHandledAfterDispatch\":\"UNKNOWN\"}\n",
                    b.node,ev,b.global?"true":"false",trace_down?"true":"false",consumed);
        }
        error->error=GDEXTENSION_CALL_OK;
    } catch (...) {

        if(control_input_trace_enabled())
            std::fprintf(stderr,"X5_GFC_INPUT {\"Owner\":\"Window.C\",\"Boundary\":\"native-input-exception\"}\n");
    }
}
}
extern "C" int x5_control_pointer_listen(x5_window* w,void* node,int global,uintptr_t token,x5_win_error* e) {
    return attempt(e,[&]{
        if (!global) {
            connect_signal(*w,node,"gui_input",ControlReceiver{w,node,token,false},slider_input);
            return;
        }


        constexpr const char *relay =
            "extends Node\n"

            "const INTERNAL_DEVICE = -2\n"
            "signal control_pointer(event)\n"
            "func _input(event: InputEvent) -> void:\n"
            "\tif event.device != INTERNAL_DEVICE:\n"
            "\t\tcontrol_pointer.emit(event)\n";
        x5_window::Value listener(*w), loop(*w), root(*w), added(*w);
        instantiate_resource(*w, "Node", listener);
        auto destroy = [w](void *object) { x5_scene_destroy(w, object); };
        std::unique_ptr<void, decltype(destroy)> owned(as_object(*w, listener), destroy);
        node = owned.get();
        attach_input_script(w, node, relay);
        connect_signal(*w,node,"control_pointer",ControlReceiver{w,node,token,true},slider_input);
        w->run(w->service("Engine"),"get_main_loop",nullptr,0,loop);
        w->run(as_object(*w,loop),"get_root",nullptr,0,root);
        const GDExtensionConstVariantPtr args[]{listener.data};
        w->run(as_object(*w,root),"add_child",args,1,added);
        owned.release();
    });
}



extern "C" int x5_tab_pointer_listen(x5_window* w,void* node,uintptr_t token,x5_win_error* e) {
    return attempt(e,[&]{
        connect_signal(*w,node,"gui_input",ControlReceiver{w,node,token,false,true},slider_input);
    });
}



extern "C" int x5_slider_empty_icons(x5_window *w,void *node,x5_win_error *e) {
    return attempt(e,[&]{
        x5_window::Value empty(*w);
        instantiate_resource(*w,"ImageTexture",empty);
        for (const char *name : {"grabber","grabber_highlight","grabber_disabled"}) {
            x5_window::Value slot(*w),out(*w);
            x5_scene_arg a{};a.kind=X5_SCENE_TEXT;a.text=name;a.length=std::strlen(name);arg(*w,slot,a);
            const GDExtensionConstVariantPtr args[]{slot.data,empty.data};
            w->run(node,"add_theme_icon_override",args,2,out);
        }
    });
}
