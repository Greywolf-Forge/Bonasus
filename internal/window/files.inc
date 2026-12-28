#include "files.h"
namespace {
struct FileSignal { x5_window *w; uintptr_t token; bool path; };
void file_signal(void *opaque, const GDExtensionConstVariantPtr *args, GDExtensionInt count,
                 GDExtensionVariantPtr, GDExtensionCallError *error) noexcept {
    auto &binding = *static_cast<FileSignal *>(opaque);
    error->error = GDEXTENSION_CALL_ERROR_INVALID_ARGUMENT;
    try {
        if (!binding.path && count == 0) {
            x5_go_file_signal(binding.token, nullptr, 0);
        } else if (binding.path && count == 1) {
            auto &w = *binding.w;
            if (w.type(args[0]) != GDEXTENSION_VARIANT_TYPE_STRING) return;
            auto convert = w.symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
                "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_STRING);
            auto drop = w.symbol<GDExtensionInterfaceVariantGetPtrDestructor>(
                "variant_get_ptr_destructor")(GDEXTENSION_VARIANT_TYPE_STRING);
            require(convert && drop, "missing Godot string ABI");
            alignas(void *) std::byte raw[sizeof(void *)]{};
            convert(raw, const_cast<void *>(args[0]));
            std::unique_ptr<void, decltype(drop)> hold(raw, drop);
            auto utf8 = w.symbol<GDExtensionInterfaceStringToUtf8Chars>("string_to_utf8_chars");
            auto size = utf8(raw, nullptr, 0);
            if (size < 0) return;
            std::string path(static_cast<size_t>(size), '\0');
            if (utf8(raw, path.data(), size) != size) return;
            x5_go_file_signal(binding.token, path.data(), path.size());
        } else return;
        error->error = GDEXTENSION_CALL_OK;
    } catch (...) {}
}
}
extern "C" int x5_file_connect(x5_window *w, void *obj, const char *name, uintptr_t token,
                               int has_path, x5_win_error *error) {
    return attempt(error, [&] {
        connect_signal(*w, obj, name, FileSignal{w, token, has_path != 0}, file_signal);
    });
}
