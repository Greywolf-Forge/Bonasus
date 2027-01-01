//go:build libgodot && linux && amd64 && cgo



#include "window.h"
#include "vertex_execution.h"
#include "source_device_limits.h"
#include "private_scene_native.h"
#include "private_image_native.h"
#include "source_renderer_frame_native.h"
#include "source_draw_native.h"
#include "water_native.h"
#include "core/extension/libgodot.h"
#include <algorithm>
#include <cmath>
#include <chrono>
#include <cstddef>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <memory>
#include <new>
#include <stdexcept>
#include <string>
#include <vector>
#include <unordered_map>

namespace {
void require(bool ok, const char *why) {
    if (!ok)
        throw std::runtime_error(why);
}
template <typename Call> int attempt(x5_win_error *err, Call f) noexcept {
    try {
        f();
        return 1;
    } catch (const std::exception &e) {
        std::snprintf(err->text, sizeof(err->text), "%s", e.what());
    } catch (...) {
        std::snprintf(err->text, sizeof(err->text), "unexpected native window error");
    }
    return 0;
}
}
#ifdef _WIN32
#include "surface_windows.hpp"
#else
#include "surface_linux.hpp"
#endif

struct source_display_code { std::string code;bool adapted=false; };
struct x5_window : NativeSurface {
    uint64_t texture_serial{};
    void *library = nullptr;
    GDExtensionObjectPtr instance = nullptr;
    decltype(&libgodot_destroy_godot_instance) destroy = nullptr;
    GDExtensionInterfaceGetProcAddress get = nullptr;
    GDExtensionInterfaceVariantCall call{};
    GDExtensionInterfaceObjectGetInstanceId object_id{};
    GDExtensionInterfaceObjectGetInstanceFromId object_for_id{};
    GDExtensionInterfaceObjectMethodBindPtrcall bound_call{};
    GDExtensionMethodBindPtr node_parent{};
    GDExtensionInterfaceVariantEvaluate evaluate{};
    GDExtensionInterfaceVariantDestroy drop{};
    GDExtensionInterfaceVariantBooleanize boolean{};
    GDExtensionInterfaceVariantGetType type{};
    GDExtensionInterfaceStringNameNewWithLatin1Chars name{};
    GDExtensionPtrDestructor drop_name{}, drop_string{};
    GDExtensionInterfaceStringNewWithUtf8CharsAndLen2 new_utf8{};
    GDExtensionInterfaceVariantGetKeyed get_keyed{};
    GDExtensionTypeFromVariantConstructorFunc as_object_ptr{}, read_rid{};
    GDExtensionVariantFromTypeConstructorFunc text{}, flag{}, real{}, vector2{}, vector3{};
    GDExtensionVariantFromTypeConstructorFunc object{}, integer{}, color{}, make_rid{}, transform3d{}, projection{}, vector4{};
    GDExtensionTypeFromVariantConstructorFunc as_int{};
    GDExtensionInterfaceGlobalGetSingleton singleton{};
    int rendering_backend = -1;
    uint32_t vertex_execution_mode = X5_VERTEX_EXECUTION_UNAVAILABLE;
    void *map_input_window = nullptr;
    bool mouse_in_window = false;
    void *flight_mouse_owner = nullptr;
    int64_t previous_mouse_mode = 0;
    float flight_motion[2]{};



    struct WaterGroupObservation {
        bool active = false;
        uint64_t group = 0, viewport = 0;
        int profile = 0;
        void *target = nullptr, *port = nullptr;
    } water_observation;


    struct {
        bool active = false;
        void *viewport = nullptr;
        int profile = 0;
        bool borrowed = false;
        int32_t shader_provider = 0;
    } world_output;
    bool measure_calls = false;
    uint64_t variant_calls = 0, variant_ns = 0;
    uint64_t draws_begun = 0, draws_completed = 0;
    bool observing_draws = false;
    uintptr_t before_draw_listener = 0;
    unsigned measuring_depth = 0;
    template <class T> T symbol(const char *s) {
        auto f = get(s);
        require(f != nullptr, s);
        return reinterpret_cast<T>(f);
    }
    struct Value {
        x5_window &owner;
        alignas(std::max_align_t) std::byte data[40]{};
        bool live = false;
        explicit Value(x5_window &w) : owner(w) {}
        ~Value() {
            if (live)
                owner.drop(data);
        }
        Value(const Value &) = delete;
    };
    bool samplingReady{};
    struct SpatialShader {
        std::weak_ptr<Value> shader;
        std::weak_ptr<Value> text;
        bool adapted = false;
        std::vector<uint16_t> observedLayouts{};
        bool scheduled = false;
    };
    bool collectLoadingShaders{};
    std::vector<std::weak_ptr<Value>> loadingShaders;
    size_t programLimit{},programBytes{};
    std::string observedPrograms;
    std::unordered_map<std::string,SpatialShader> spatialShaders;



    struct ReleasedShader {
        std::string code;
        std::shared_ptr<Value> shader;
    };
    static constexpr size_t shaderHistorySize = 64;
    ReleasedShader shaderHistory[shaderHistorySize];
    size_t nextShader = 0;
    bool keepShaders = false;

    void releaseSpatialShader(std::string &code, std::shared_ptr<Value> &shader) noexcept {
        if (!shader || shader.use_count() != 1) return;
        if (!keepShaders) {
            spatialShaders.erase(code);
            return;
        }


        auto &slot = shaderHistory[nextShader];
        nextShader = (nextShader + 1) % shaderHistorySize;
        if (slot.shader && slot.shader.use_count() == 1) spatialShaders.erase(slot.code);
        slot.code.swap(code);
        slot.shader.swap(shader);
    }
    struct Name {
        x5_window &owner;
        alignas(void *) std::byte data[sizeof(void *)]{};
        Name(x5_window &w, const char *s) : owner(w) { w.name(data, s, false); }
        Name(const Name &) = delete;
        ~Name() { owner.drop_name(data); }
    };


    std::unordered_map<std::string, Name> names;


    std::unordered_map<std::string, Value> field_keys;
    std::string lookup;
    Name &intern(const char *s) {
        lookup.assign(s);
        return names.try_emplace(lookup, *this, s).first->second;
    }
    void bind() {
        require(get != nullptr, "missing LibGodot initialization");
        GDExtensionGodotVersion2 v{};
        symbol<GDExtensionInterfaceGetGodotVersion2>("get_godot_version2")(&v);
        require(v.major == 4 && v.minor == 8 && v.patch == 0 && v.status &&
                    std::strcmp(v.status, "stable") == 0,
                "unexpected LibGodot version");
        call = symbol<decltype(call)>("variant_call");
        object_id = symbol<decltype(object_id)>("object_get_instance_id");
        object_for_id = symbol<decltype(object_for_id)>("object_get_instance_from_id");
        evaluate = symbol<decltype(evaluate)>("variant_evaluate");
        drop = symbol<decltype(drop)>("variant_destroy");
        boolean = symbol<decltype(boolean)>("variant_booleanize");
        type = symbol<decltype(type)>("variant_get_type");
        name = symbol<decltype(name)>("string_name_new_with_latin1_chars");
        auto d = symbol<GDExtensionInterfaceVariantGetPtrDestructor>("variant_get_ptr_destructor");
        auto c = symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>(
            "get_variant_from_type_constructor");
        auto t = symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor");
        drop_name = d(GDEXTENSION_VARIANT_TYPE_STRING_NAME);

        drop_string = d(GDEXTENSION_VARIANT_TYPE_STRING);
        new_utf8 = symbol<decltype(new_utf8)>("string_new_with_utf8_chars_and_len2");
        get_keyed = symbol<decltype(get_keyed)>("variant_get_keyed");
        as_object_ptr = t(GDEXTENSION_VARIANT_TYPE_OBJECT);
        text = c(GDEXTENSION_VARIANT_TYPE_STRING);
        flag = c(GDEXTENSION_VARIANT_TYPE_BOOL);
        real = c(GDEXTENSION_VARIANT_TYPE_FLOAT);
        vector2 = c(GDEXTENSION_VARIANT_TYPE_VECTOR2);
        vector3 = c(GDEXTENSION_VARIANT_TYPE_VECTOR3);
        transform3d = c(GDEXTENSION_VARIANT_TYPE_TRANSFORM3D);
        vector4 = c(GDEXTENSION_VARIANT_TYPE_VECTOR4);
        projection = c(GDEXTENSION_VARIANT_TYPE_PROJECTION);
        require(transform3d != nullptr, "missing Transform3D constructor");
        require(drop_string && as_object_ptr && text && flag && real && vector2 && vector3,
                "incomplete Godot scene argument ABI");
        make_rid = c(GDEXTENSION_VARIANT_TYPE_RID);
        read_rid = t(GDEXTENSION_VARIANT_TYPE_RID);
        require(make_rid && read_rid, "incomplete Godot RID ABI");
        object = c(GDEXTENSION_VARIANT_TYPE_OBJECT);
        integer = c(GDEXTENSION_VARIANT_TYPE_INT);
        color = c(GDEXTENSION_VARIANT_TYPE_COLOR);
        as_int = t(GDEXTENSION_VARIANT_TYPE_INT);
        singleton = symbol<decltype(singleton)>("global_get_singleton");
        require(drop_name && object && integer && color && as_int, "incomplete Godot Variant ABI");
    }

    GDExtensionObjectPtr parent(GDExtensionObjectPtr node) {
        if (!node_parent) {
            auto find = symbol<GDExtensionInterfaceClassdbGetMethodBind>("classdb_get_method_bind");
            bound_call = symbol<decltype(bound_call)>("object_method_bind_ptrcall");
            Name &owner = intern("Node");
            node_parent = find(owner.data, intern("get_parent").data, 3160264692);
            require(node_parent != nullptr, "LibGodot changed Node.get_parent");
        }
        GDExtensionObjectPtr out{};
        bound_call(node_parent, node, nullptr, &out);
        return out;
    }
    void run(GDExtensionObjectPtr obj, const char *method, const GDExtensionConstVariantPtr *args,
             int count, Value &out) {
        require(obj != nullptr, "missing Godot object");
        Value receiver(*this);
        object(receiver.data, &obj);
        receiver.live = true;
        run_on(receiver, intern(method), method, args, count, out);
    }


    void run_on(Value &receiver, Name &key, const char *method, const GDExtensionConstVariantPtr *args,
                int count, Value &out) {
        GDExtensionCallError error{};
        if (measure_calls) {
            ++variant_calls;
            const bool outer = measuring_depth++ == 0;
            using Clock = std::chrono::steady_clock;
            const auto start = outer ? Clock::now() : Clock::time_point{};
            call(receiver.data, key.data, args, count, out.data, &error);
            --measuring_depth;
            if (outer)
                variant_ns += std::chrono::duration_cast<std::chrono::nanoseconds>(Clock::now() - start).count();
        } else {
            call(receiver.data, key.data, args, count, out.data, &error);
        }
        out.live = true;
        require(error.error == GDEXTENSION_CALL_OK, method);
    }
    GDExtensionObjectPtr service(const char *id) {
        return singleton(intern(id).data);
    }
    bool lifecycle(const char *method) {
        Value v(*this);
        run(instance, method, nullptr, 0, v);
        require(type(v.data) == GDEXTENSION_VARIANT_TYPE_BOOL, method);
        return boolean(v.data);
    }
    uint64_t handle(int64_t kind) {
        Value arg(*this), win(*this), result(*this);
        int64_t index = 0;
        integer(arg.data, &kind);
        arg.live = true;
        integer(win.data, &index);
        win.live = true;
        const GDExtensionConstVariantPtr args[]{arg.data, win.data};
        run(service("DisplayServer"), "window_get_native_handle", args, 2, result);
        require(type(result.data) == GDEXTENSION_VARIANT_TYPE_INT,
                "invalid native window handle type");
        int64_t number{};
        as_int(&number, result.data);
        require(number != 0, "missing native window handle");
        return number;
    }
    ~x5_window() {
        for (auto &slot : shaderHistory) slot.shader.reset();
        spatialShaders.clear();
        field_keys.clear();
        names.clear();
        detach();
        if (instance && destroy)
            destroy(instance);
        if (library)
            close_library(library);
    }
};

namespace {
constexpr const char *text_driver = "fallback";
std::string checked_string(x5_window &w, x5_window::Value &value, const char *method, size_t capacity) {
    require(w.type(value.data) == GDEXTENSION_VARIANT_TYPE_STRING, method);
    auto convert = w.symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
        "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_STRING);
    auto drop = w.symbol<GDExtensionInterfaceVariantGetPtrDestructor>(
        "variant_get_ptr_destructor")(GDEXTENSION_VARIANT_TYPE_STRING);
    auto utf8 = w.symbol<GDExtensionInterfaceStringToUtf8Chars>("string_to_utf8_chars");
    require(convert && drop, "service string ABI unavailable");
    alignas(void *) unsigned char text[sizeof(void *)]{};
    convert(text, value.data);
    std::unique_ptr<void, decltype(drop)> owned(text, drop);
    auto n = utf8(text, nullptr, 0);
    require(n > 0 && static_cast<size_t>(n) < capacity, method);
    std::string out(static_cast<size_t>(n), '\0');
    require(utf8(text, out.data(), n) == n, method);
    return out;
}
std::string service_string(x5_window &w, const char *service, const char *method, size_t capacity) {
    x5_window::Value value(w);
    auto receiver = w.service(service);
    require(receiver != nullptr, service);
    w.run(receiver, method, nullptr, 0, value);
    return checked_string(w, value, method, capacity);
}
void check_text_driver(x5_window &w) {
    x5_window::Value primary(w), name(w);
    w.run(w.service("TextServerManager"), "get_primary_interface", nullptr, 0, primary);
    w.run_on(primary, w.intern("get_short_name"), "get_short_name", nullptr, 0, name);
    const auto actual = checked_string(w, name, "get_short_name", 64);
    if (actual != text_driver)
        throw std::runtime_error("unexpected Godot text driver: " + actual + ", expected " + text_driver);
}
x5_renderer_identity renderer_identity(x5_window &w) {
    x5_renderer_identity out{};
    const auto method = service_string(w, "RenderingServer", "get_current_rendering_method", sizeof(out.method));
    const auto driver = service_string(w, "RenderingServer", "get_current_rendering_driver_name", sizeof(out.driver));
    if (method == "gl_compatibility" && driver == "opengl3")
        out.backend = X5_RENDERER_COMPATIBILITY;
    else if (method == "forward_plus" && driver == "vulkan")
        out.backend = X5_RENDERER_FORWARD_PLUS;
    else
        throw std::runtime_error("unsupported actual renderer pair: " + method + "/" + driver);
    std::memcpy(out.method, method.data(), method.size());
    std::memcpy(out.driver, driver.data(), driver.size());
    const auto adapter = service_string(w, "RenderingServer", "get_video_adapter_name", sizeof(out.adapter));
    std::memcpy(out.adapter, adapter.data(), adapter.size());
    return out;
}
thread_local x5_window *opening = nullptr;
void level(void *, GDExtensionInitializationLevel) {}
GDExtensionBool init(GDExtensionInterfaceGetProcAddress get, GDExtensionClassLibraryPtr library,
                     GDExtensionInitialization *out) {
    if (!opening || !get || !library || !out)
        return 0;
    opening->get = get;
    out->minimum_initialization_level = GDEXTENSION_INITIALIZATION_CORE;
    out->userdata = opening;
    out->initialize = level;
    out->deinitialize = level;
    return 1;
}
}

extern "C" void x5_window_keep_spatial_shaders(x5_window *w) {
    w->keepShaders = true;
}

extern "C" x5_window *x5_window_open_v3(x5_library_file fd, const char *project, int width, int height,
                                        int fullscreen, int backend, x5_win_error *err) {
    std::unique_ptr<x5_window> w;
    if (!attempt(err, [&] {
            require(fullscreen == 0 || fullscreen == 1, "invalid initial window mode");
            require(backend == X5_RENDERER_COMPATIBILITY || backend == X5_RENDERER_FORWARD_PLUS,
                    "invalid requested rendering backend");
            const bool compatibility = backend == X5_RENDERER_COMPATIBILITY;
            Directory cwd;
            preflight_surface(compatibility);
            w = std::make_unique<x5_window>();
            w->library = open_provider(fd);
            auto create = reinterpret_cast<decltype(&libgodot_create_godot_instance)>(
                library_symbol(w->library, "libgodot_create_godot_instance"));
            w->destroy = reinterpret_cast<decltype(w->destroy)>(
                library_symbol(w->library, "libgodot_destroy_godot_instance"));
            require(create && w->destroy, "LibGodot lacks factory");
            std::vector<std::string> args{"bonasus",
                                          "--quiet",
                                          "--disable-crash-handler",
                                          "--audio-driver",
                                          "Dummy",
                                          "--text-driver",
                                          text_driver,
                                          "--path",
                                          project,
                                          "--display-driver",
                                          display_driver,
                                          "--rendering-method",
                                          compatibility ? "gl_compatibility" : "forward_plus",
                                          "--rendering-driver",
                                          compatibility ? "opengl3" : "vulkan",
                                          fullscreen ? "--fullscreen" : "--windowed",
                                          "--resolution",
                                          std::to_string(width) + "x" + std::to_string(height)};
            std::vector<char *> argv;
            for (auto &s : args)
                argv.push_back(s.data());
            argv.push_back(nullptr);
            opening = w.get();
            w->instance = create(static_cast<int>(args.size()), argv.data(), init);
            opening = nullptr;
            require(w->instance != nullptr, "LibGodot creation failed");
            w->bind();
            require(w->lifecycle("start"), "GodotInstance.start failed");
            check_text_driver(*w);
            const auto actual = renderer_identity(*w);
            require(actual.backend == backend, "actual renderer differs from explicit request; fallback refused");
            w->rendering_backend = actual.backend;
            w->vertex_execution_mode = X5_VERTEX_PROGRAMMABLE_ONLY;
            w->attach(*w);
        })) {
        opening = nullptr;
        return nullptr;
    }
    return w.release();
}

extern "C" x5_window *x5_window_open_v2(x5_library_file fd, const char *project, int width, int height,
                                        int fullscreen, x5_win_error *err) {
    return x5_window_open_v3(fd, project, width, height, fullscreen,
                             X5_RENDERER_COMPATIBILITY, err);
}
extern "C" int x5_window_renderer_identity_v1(x5_window *w, x5_renderer_identity *out,
                                               x5_win_error *err) {
    return attempt(err, [&] {
        require(w && out, "missing renderer identity receiver");
        const auto actual = renderer_identity(*w);
        require(actual.backend == w->rendering_backend, "renderer incarnation identity changed");
        *out = actual;
    });
}
extern "C" int x5_window_user_data_dir(x5_window *w, char *out, size_t capacity, x5_win_error *e) {
    return attempt(e, [&] {
        require(w && out, "missing user directory receiver");
        const auto dir = service_string(*w, "OS", "get_user_data_dir", capacity);
        std::memcpy(out, dir.c_str(), dir.size() + 1);
    });
}
extern "C" int x5_window_poll_input_v1(x5_window *w, x5_win_error *e) {
    return attempt(e, [&] {
        x5_window::Value out(*w);
        w->run(w->service("DisplayServer"), "process_events", nullptr, 0, out);
    });
}
extern "C" int x5_window_step_v1(x5_window *w, int *stop, x5_win_error *e) {
    return attempt(e, [&] { *stop = w->lifecycle("iteration"); });
}
extern "C" int x5_window_color_v1(x5_window *w, float r, float g, float b, x5_win_error *e) {
    return attempt(e, [&] {
        x5_window::Value v(*w), out(*w);
        float rgba[]{r, g, b, 1};
        w->color(v.data, rgba);
        v.live = true;
        const GDExtensionConstVariantPtr args[]{v.data};
        w->run(w->service("RenderingServer"), "set_default_clear_color", args, 1, out);
    });
}
extern "C" int x5_window_close_v1(x5_window *w, x5_win_error *e) {
    return attempt(e, [&] {
        Directory cwd;
        delete w;
    });
}
extern "C" void x5_window_inventory_free_v1(x5_inventory *out) {
    for (size_t i = 0; i < out->count; i++) {
        std::free(out->outputs[i].name);
        std::free(out->outputs[i].modes);
    }
    std::free(out->outputs);
    *out = {};
}
#ifdef _WIN32
#include "surface_windows.inc"
#else
#include "surface_linux.inc"
#endif
extern "C" int x5_window_renderer_v1(x5_window *w, char **out, x5_win_error *e) {
    return attempt(e, [&] {
        x5_window::Value val(*w);
        w->run(w->service("RenderingServer"), "get_video_adapter_name", nullptr, 0, val);
        require(w->type(val.data) == GDEXTENSION_VARIANT_TYPE_STRING,
                "Godot returned no video adapter name");
        auto convert = w->symbol<GDExtensionInterfaceGetVariantToTypeConstructor>(
            "get_variant_to_type_constructor")(GDEXTENSION_VARIANT_TYPE_STRING);
        auto drop = w->symbol<GDExtensionInterfaceVariantGetPtrDestructor>(
            "variant_get_ptr_destructor")(GDEXTENSION_VARIANT_TYPE_STRING);
        auto utf8 = w->symbol<GDExtensionInterfaceStringToUtf8Chars>("string_to_utf8_chars");
        require(convert && drop, "no string conversion ABI");
        alignas(void *) unsigned char str[sizeof(void *)]{};
        convert(str, val.data);
        std::unique_ptr<void, decltype(drop)> owned(str, drop);
        auto n = utf8(str, nullptr, 0);
        require(n > 0, "empty renderer name");
        auto *text = static_cast<char *>(std::calloc(static_cast<size_t>(n) + 1, 1));
        if (!text)
            throw std::bad_alloc();
        std::unique_ptr<char, decltype(&std::free)> temporary(text, std::free);
        require(utf8(str, text, n) == n, "renderer name conversion failed");
        *out = temporary.release();
    });
}

namespace {
void vulkan_samples(x5_window &, int &, std::vector<int> &, std::vector<int> &);
std::vector<int> samples_for(PFNGLGETINTERNALFORMATIVPROC query, GLenum format) {
    GLint count = -1;
    query(GL_RENDERBUFFER, format, GL_NUM_SAMPLE_COUNTS, 1, &count);
    require(glGetError() == GL_NO_ERROR && count >= 0, "invalid GL sample-count census");
    std::vector<int> rows(static_cast<size_t>(count));
    if (count) {
        query(GL_RENDERBUFFER, format, GL_SAMPLES, count, rows.data());
        require(glGetError() == GL_NO_ERROR, "GL sample-count observation failed");
    }
    GLint again = -1;
    query(GL_RENDERBUFFER, format, GL_NUM_SAMPLE_COUNTS, 1, &again);
    require(glGetError() == GL_NO_ERROR && again == count, "GL sample-count census changed");
    int last = 0;
    for (auto n : rows) {
        require(n > 0 && (!last || n < last), "invalid GL sample-count order");
        last = n;
    }
    return rows;
}
}
extern "C" void x5_window_samples_free_v1(x5_samples *out) {
    std::free(out->color);
    std::free(out->depth);
    *out = {};
}
extern "C" int x5_window_shader_caps(x5_window *w,int *supported,int *texture_units,x5_win_error *e){
 return attempt(e,[&]{
 require(w->rendering_backend == X5_RENDERER_COMPATIBILITY, "plot shader caps are unqualified for Forward+");
 require(w->owns_gl(w->handle(3)),"shader probe requires the current mapped window");
 GLint version{},vertex{},textures{};glGetIntegerv(GL_MAJOR_VERSION,&version);
 glGetIntegerv(GL_MAX_VERTEX_UNIFORM_COMPONENTS,&vertex);glGetIntegerv(GL_MAX_TEXTURE_IMAGE_UNITS,&textures);
 require(glGetError()==GL_NO_ERROR && textures>=0,"renderer shader capabilities unavailable");
 *supported=version>=2 && vertex>=4*3*20 && textures>=2;
 *texture_units=textures;
 });
}
extern "C" int x5_window_samples_v1(x5_window *w, x5_samples *out, x5_win_error *e) {
    *out = {};
    auto ok = attempt(e, [&] {
        auto copy = [](const std::vector<int> &rows, int *&ptr, size_t &n) {
            n = rows.size();
            if (!n)
                return;
            ptr = static_cast<int *>(std::calloc(n, sizeof(int)));
            if (!ptr)
                throw std::bad_alloc();
            std::copy(rows.begin(), rows.end(), ptr);
        };
        if (w->rendering_backend == X5_RENDERER_FORWARD_PLUS) {
            std::vector<int> color, depth;
            vulkan_samples(*w, out->max, color, depth);
            copy(color, out->color, out->colors);
            copy(depth, out->depth, out->depths);
            return;
        }
        require(w->rendering_backend == X5_RENDERER_COMPATIBILITY, "unknown sample census backend");
        require(w->owns_gl(w->handle(3)),
                "window does not own the current OpenGL context");
        GLint major = -1, minor = -1;
        glGetIntegerv(GL_MAJOR_VERSION, &major);
        glGetIntegerv(GL_MINOR_VERSION, &minor);
        require(glGetError() == GL_NO_ERROR, "cannot inspect active OpenGL version");
        bool available = major > 4 || (major == 4 && minor >= 2);
        if (!available) {
            auto ext = reinterpret_cast<PFNGLGETSTRINGIPROC>(
                gl_symbol("glGetStringi"));
            require(ext != nullptr, "cannot enumerate OpenGL extensions");
            GLint count = -1;
            glGetIntegerv(GL_NUM_EXTENSIONS, &count);
            require(glGetError() == GL_NO_ERROR && count >= 0, "invalid GL extension count");
            for (int i = 0; i < count && !available; i++) {
                auto name = ext(GL_EXTENSIONS, i);
                require(glGetError() == GL_NO_ERROR && name, "invalid GL extension name");
                available = std::strcmp(reinterpret_cast<const char *>(name),
                                        "GL_ARB_internalformat_query") == 0;
            }
        }
        require(available, "active GL context lacks internal format query");
        auto query = reinterpret_cast<PFNGLGETINTERNALFORMATIVPROC>(
            gl_symbol("glGetInternalformativ"));
        require(query != nullptr, "GL has no internal format query");
        glGetIntegerv(GL_MAX_SAMPLES, &out->max);
        require(glGetError() == GL_NO_ERROR && out->max >= 0,
                "invalid renderer maximum sample count");
        auto color = samples_for(query, GL_RGBA8), depth = samples_for(query, GL_DEPTH24_STENCIL8);
        copy(color, out->color, out->colors);
        copy(depth, out->depth, out->depths);
    });
    if (!ok)
        x5_window_samples_free_v1(out);
    return ok;
}

#include "scene.h"
#include "scene.inc"
#include "rich_point.inc"
#include "root_extent.inc"
#include "frame_timing.inc"
#include "texture.h"
#include "texture.inc"
#include "rendering_limits.inc"
#include "edit_caret.h"
#include "edit_caret.inc"
#include "rgba_surface.inc"
#include "font.inc"
#ifdef X5_FONT_CROP_WITNESS
#include "font_bound_witness.inc"
#endif

#include "connect.inc"
#include "frame_draw.inc"
#include "gfc_signal.inc"
#include "files.inc"
#include "file_tree.inc"
#include "pointer.inc"
#include "mouse_enter_context.inc"
#include "slider.inc"
#include "tab_skin.inc"
#include "pull_down.inc"

#include "surface.inc"
#include "polygon.inc"
#include "lighting.inc"

#include "unit_mesh.inc"
#include "dds_cube.inc"
#include "vertex_execution.inc"
#include "source_device_limits.inc"
#include "vulkan_samples.inc"
#include "private_scene_native.inc"
#include "source_renderer_onscreen_native.inc"
#include "private_image_native.inc"
#include "source_renderer_frame_native.inc"
#include "source_normal_provenance_native.inc"
#include "source_early_frame_native.inc"
#include "source_draw_native.inc"
#include "source_geometry_frontier_native.inc"
#include "water_native.inc"
#include "shader_factory_backend.inc"
#ifdef X5_SHADER_COMPILE_PROBE
#include "shader_compile_probe.inc"
#endif
#include "minimap_capture.inc"
#ifdef _WIN32
#include "cursor_windows.inc"
#else
#include "cursor.inc"
#endif
