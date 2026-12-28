#include "gfc_signal.h"
namespace {
struct BoundSignal {
    x5_window* window;
    uintptr_t owner;
    uint64_t dialog;
    int64_t index;
    bool notice = false;
};

void scene_signal_call(void* opaque, const GDExtensionConstVariantPtr *args, GDExtensionInt count,
                       GDExtensionVariantPtr, GDExtensionCallError* error) noexcept {
    auto* signal = static_cast<BoundSignal*>(opaque);
    int64_t number = 0;
    error->error = GDEXTENSION_CALL_ERROR_INVALID_ARGUMENT;
    try {
        auto &w = *signal->window;
        if (!signal->notice && count == 1) {
            switch (w.type(args[0])) {
            case GDEXTENSION_VARIANT_TYPE_BOOL:
                number = w.boolean(args[0]) != 0;
                break;
            case GDEXTENSION_VARIANT_TYPE_INT:
                w.as_int(&number, const_cast<void*>(args[0]));
                break;
            case GDEXTENSION_VARIANT_TYPE_FLOAT: {
                double n;
                auto read=w.symbol<GDExtensionInterfaceGetVariantToTypeConstructor>("get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_FLOAT);
                read(&n, const_cast<void*>(args[0]));
                if (!std::isfinite(n) || n < INT32_MIN || n > INT32_MAX || std::trunc(n) != n) return;
                number=static_cast<int64_t>(n);
                break;
            }
            default:
                return;
            }
        } else if (!signal->notice && count != 0) {
            return;
        }
        x5_go_window_signal(signal->owner,signal->dialog,signal->index,number);
        error->error=GDEXTENSION_CALL_OK;
    } catch (...) {}
}
}
extern "C" int x5_scene_listen(x5_window* w, void* obj, const char* name, uintptr_t token,
                               uint64_t dialog,int64_t index,x5_win_error* e) {
    return attempt(e,[&] {
        connect_signal(*w,obj,name,BoundSignal{w,token,dialog,index},scene_signal_call);
    });
}



extern "C" int x5_scene_notice(x5_window* w, void* obj, const char* name, uintptr_t token, x5_win_error* e) {
    return attempt(e,[&] {
        connect_signal(*w,obj,name,BoundSignal{w,token,0,0,true},scene_signal_call);
    });
}
