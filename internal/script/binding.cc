//go:build bts319 && linux && amd64 && cgo

#include "bridge.h"
#include "../gamecore/environment.hpp"
#include <Python.h>
#include <pybind11/embed.h>
#include <algorithm>
#include <cmath>
#include <limits>
#include <cstdio>
#include <cstring>
#include <vector>
#include <list>
#include <cstdlib>
#include "../gamecore/image.hpp"
#include <filesystem>
#include <memory>
#include <stdexcept>
#include <string>
#include <thread>

extern "C" double x5_go_windows_clock();
void x5_bind_replay_maps(PyObject*,PyObject*,void*,void*);
void x5_bind_scenario_rebuild(PyObject*,void*,void*);
void x5_publish_profile_readers(PyObject*,PyObject*,uintptr_t);
bool x5_read_gfc_plot(PyObject*,void*,void*,x5_gfc_plot&);
void x5_bind_messages(PyObject *,void *,void *);
void x5_bind_event_popups(PyObject*,PyObject*,uintptr_t);
void x5_bind_signs(PyObject*,PyObject*,uintptr_t,void*,void*);
void x5_bind_popup(PyObject*,PyObject*,void*,void*);
std::shared_ptr<void> x5_publish_fractal(PyObject*,void*,void*);
namespace py = pybind11;
namespace {
using set_module_t = int (*)(PyObject *);
using publish_t = void (*)();
struct controls {
    x5abi::SDKScope sdk;
    uint32_t old_mxcsr = x5abi::mxcsr();
    void verify() const {
        if (x5abi::cw()!=0x007f || ((x5abi::mxcsr()^old_mxcsr)&0xffc0u))
            throw std::runtime_error("Python changed SDK FPU controls");
    }
};

template<class T> T entry(void *provider,void *base,const char *name) {
    auto ptr=x5abi::lookup(provider,name);
    if (!x5abi::address_in_image(ptr,base)) throw std::runtime_error(name);
    return reinterpret_cast<T>(ptr);
}

void failure(x5_python_failure *f,const char *why) { std::snprintf(f->message,sizeof(f->message),"%s",why); }

template<class F> int attempt(x5_python_failure *f,F run) noexcept {
    try {controls fp;run();fp.verify();return 1;}
    catch(const std::exception& e){failure(f,e.what());}
    catch(...){failure(f,"unknown Python binding error");}
    return 0;
}





template<class F> int callback(x5_python *p,x5_python_failure *f,F run) noexcept;

[[noreturn]] void terminal(const char *why) {
    std::fprintf(stderr,"X5 terminal CPython error: %s\n",why);
    std::fflush(stderr);
    std::_Exit(70);
}
}

struct __attribute__((visibility("hidden"))) x5_python {
    void *provider=nullptr, *base=nullptr;
    std::shared_ptr<void> fractals;
    set_module_t set_module;
    PyObject *module=nullptr;
    PyObject *bootstrap=nullptr;
    bool registered=false;
    py::detail::internals *registry=nullptr;
};

namespace {
template<class F> int callback(x5_python *p,x5_python_failure *f,F run) noexcept {
    return attempt(f,[&] {
        try { run(); }
        catch(py::error_already_set &error) {
            auto bootstrap=py::reinterpret_borrow<py::module_>(p->bootstrap);
            if(py::hasattr(bootstrap,"_GFCBridgeError") && error.matches(bootstrap.attr("_GFCBridgeError")))throw;
            failure(f,error.what());
            f->script=1;

            error.restore();PyErr_PrintEx(0);
        }
    });
}
}




static void close_python(x5_python *p) {
    if (!PyGILState_Check()) terminal("finalization off Python owner thread");
    if (p->registered && p->set_module(nullptr)!=1) terminal("binding registry detach failed");
    Py_CLEAR(p->bootstrap);
    Py_CLEAR(p->module);
    if (Py_FinalizeEx()!=0 || Py_IsInitialized()) terminal("Python finalization failed");
    if (p->registry) {
        const auto &r=*p->registry;
        const bool clean=std::all_of(r.registered_types_py.begin(),r.registered_types_py.end(),
                    [](const auto &entry){return entry.second.empty();});
        if (!clean || !r.registered_types_cpp.empty() || !r.registered_instances.empty()
                || !r.patients.empty() || !r.native_enum_type_map.empty()) {
            std::fprintf(stderr, "Python registry after shutdown: types=%zu instances=%zu patients=%zu enums=%zu\n",
                         r.registered_types_cpp.size(), r.registered_instances.size(),
                         r.patients.size(), r.native_enum_type_map.size());
            size_t shown=0;
            for (const auto &item:r.registered_types_cpp) {
                if (++shown>12) break;
                std::fprintf(stderr, "retained type %s\n", item.first.name());
            }
            terminal("live SDK Python objects after finalization");
        }
    }
}

extern "C" x5_python *x5_python_start_v1(void *provider,void *base,const char *bootstrap,const char *application_executable,x5_python_failure *f) {
    std::unique_ptr<x5_python> p;
    bool initialized=false;
    if (!attempt(f,[&] {
        if(Py_IsInitialized()) throw std::runtime_error("Python already initialized");
        const auto set=entry<set_module_t>(provider,base,"x3_set_python_module");
        const auto publish=entry<publish_t>(provider,base,"_Z18DLLPublishToPythonv");
#ifdef _WIN32
        using Identity=decltype(&Py_IsInitialized)(*)();
        auto actual=entry<Identity>(provider,base,"x5_python_identity_v1")();
        if (actual != &Py_IsInitialized)
            throw std::runtime_error("host and GameCore resolve different Python providers");
        auto home=std::filesystem::path(x5abi::module_path(reinterpret_cast<void*>(actual))).parent_path().u8string();
#else
        const auto actual=dlsym(provider,"Py_IsInitialized");
        Dl_info loaded{};
        if(!actual || actual!=reinterpret_cast<void*>(&Py_IsInitialized) || !dladdr(actual,&loaded))
            throw std::runtime_error("host and GameCore resolve different Python providers");
        auto home=std::filesystem::canonical(loaded.dli_fname).parent_path().parent_path().string();
#endif
        p=std::make_unique<x5_python>();
        p->set_module=set;


        PyPreConfig preconfig; PyPreConfig_InitIsolatedConfig(&preconfig);
        preconfig.utf8_mode=1;
        auto status=Py_PreInitialize(&preconfig);
        if(PyStatus_Exception(status)) throw std::runtime_error("Python UTF-8 preinitialization failed");
        PyConfig config; PyConfig_InitIsolatedConfig(&config);
        config.write_bytecode=0; config.site_import=0; config.install_signal_handlers=0;
        status=PyConfig_SetBytesString(&config,&config.home,home.c_str());
        if(PyStatus_Exception(status)){PyConfig_Clear(&config);throw std::runtime_error("Python home setup failed");}


        if(application_executable) {
            status=PyConfig_SetBytesString(&config,&config.executable,application_executable);
            if(PyStatus_Exception(status)){PyConfig_Clear(&config);throw std::runtime_error("Python application executable setup failed");}
        }
        status=Py_InitializeFromConfig(&config);PyConfig_Clear(&config);
        if(PyStatus_Exception(status)) terminal("partial Python initialization");
        initialized=true;
        if(!PyGILState_Check()) terminal("missing initial GIL");
        p->module=PyModule_New("CvPythonExtensions");
        if(!p->module || PyDict_SetItemString(PyImport_GetModuleDict(),"CvPythonExtensions",p->module)<0)
            throw py::error_already_set();
        if(!set(p->module)) {
            if (PyErr_Occurred()) throw py::error_already_set();
            throw std::runtime_error("GameCore refused binding registry");
        }
        p->registered=true;
        auto module=py::reinterpret_borrow<py::module_>(p->module);
        if(module.attr("_x3_pybind_version").cast<unsigned long>()!=PYBIND11_VERSION_HEX)
            throw std::runtime_error("GameCore/host pybind version mismatch");
        p->registry=&py::detail::get_internals();
        p->registry->registered_types_py.try_emplace(&PyBaseObject_Type);
        p->registry->registered_types_py.try_emplace(reinterpret_cast<PyTypeObject*>(p->registry->instance_base));
        publish();
        if(PyErr_Occurred()) throw py::error_already_set();
        p->provider=provider;
        p->base=base;
        p->fractals=x5_publish_fractal(p->module,provider,base);
        module.attr("true")=py::bool_(true);
        module.attr("false")=py::bool_(false);
        p->bootstrap=PyModule_New("_x5_script_loader");
        if(!p->bootstrap) throw py::error_already_set();
        py::reinterpret_borrow<py::module_>(p->bootstrap).def("_x5_windows_clock", &x5_go_windows_clock);
        py::exec(bootstrap,py::reinterpret_borrow<py::dict>(PyModule_GetDict(p->bootstrap)));
        x5_bind_replay_maps(p->module,p->bootstrap,provider,base);
        x5_bind_messages(p->bootstrap,provider,base);
        x5_bind_scenario_rebuild(p->bootstrap,provider,base);
        py::reinterpret_borrow<py::module_>(p->bootstrap).attr("bind_map_rebuild")(module);
        x5_bind_popup(p->module,p->bootstrap,provider,base);
    })) {
        if(initialized){controls fp; close_python(p.get());}
        return nullptr;
    }
    return p.release();
}

extern "C" int x5_python_close_v1(x5_python *p,x5_python_failure *f) {
    std::unique_ptr<x5_python> owned(p);
    return attempt(f,[&]{close_python(p);});
}

extern "C" int x5_python_scenario_read_v1(x5_python *p,const char *filename,const void *data,size_t n,char **out,x5_python_failure *f) {
    return attempt(f,[&]{
        if(!p || !PyGILState_Check() || n>PY_SSIZE_T_MAX)throw std::runtime_error("invalid WorldBuilder source");
        auto loader=py::reinterpret_borrow<py::module_>(p->bootstrap);
        auto metadata=loader.attr("scenario_read")(py::str(filename),py::bytes(n?static_cast<const char*>(data):"",n));
        auto encoded=py::module_::import("json").attr("dumps")(metadata).cast<std::string>();
        *out=::strdup(encoded.c_str());
        if(!*out)throw std::bad_alloc();
    });
}

extern "C" int x5_scenario_phase_v1(x5_python *p,const char *filename,const char *phase,x5_python_failure *f) {
    return attempt(f,[&]{
        if(!p || !PyGILState_Check())throw std::runtime_error("WorldBuilder outside live interpreter");
        auto loader=py::reinterpret_borrow<py::module_>(p->bootstrap);
        auto result=loader.attr("scenario_apply")(filename,phase);
        if(!PyLong_Check(result.ptr()) || result.cast<int>()!=0)throw std::runtime_error(std::string("WorldBuilder failed at ")+phase);
    });
}

extern "C" int x5_python_state_v1(x5_python *p,int load,const void *src,size_t n,void **out,size_t *size,x5_python_failure *f) {
    return attempt(f,[&]{
        if(!p || !PyGILState_Check() || n>PY_SSIZE_T_MAX || (n && !src))throw std::runtime_error("invalid Python save callback input");
        auto input=py::bytes(n?static_cast<const char*>(src):"",n);
        auto result=py::reinterpret_borrow<py::module_>(p->bootstrap).attr("saved_python_state")(bool(load),input);
        char *bytes{};Py_ssize_t used{};
        if(PyBytes_AsStringAndSize(result.ptr(),&bytes,&used)<0)throw py::error_already_set();
        if(used){
            *out=std::malloc(used);if(!*out)throw std::bad_alloc();std::memcpy(*out,bytes,used);
        }
        *size=static_cast<size_t>(used);
    });
}

extern "C" int x5_python_screen_time_v1(x5_python *p,int32_t id,float seconds,x5_python_failure *f) {
    return callback(p,f,[&]{
        auto modules=py::reinterpret_borrow<py::dict>(PyImport_GetModuleDict());
        modules["CvScreensInterface"].attr("update")(py::make_tuple(id,seconds));
    });
}

extern "C" int x5_python_member_v1(x5_python *p,const char *name,const char *member,const int64_t *values,size_t count,int call,int64_t *result,x5_python_failure *f) {
    return callback(p,f,[&]{
        py::dict modules=py::reinterpret_borrow<py::dict>(PyImport_GetModuleDict());
        auto value=modules[name].attr(member).cast<py::object>();
        if(call) {
            py::tuple args(count);
            for(size_t i=0;i<count;++i) args[i]=py::int_(values[i]);
            value=value(args);
        }
        if (!result) return;
        if (!PyLong_Check(value.ptr())) throw std::runtime_error("Python member did not return an integer");
        *result=value.cast<int64_t>();
    });
}



extern "C" int x5_map_index_args_v1(const int32_t *indexes,size_t count,void **result,x5_python_failure *f) {
    return attempt(f,[&]{
        if(!PyGILState_Check())throw std::runtime_error("map indices outside interpreter owner");
        py::tuple values(count);
        for(size_t i=0;i<count;++i)values[i]=py::int_(indexes[i]);
        *result=py::make_tuple(values).release().ptr();
    });
}


extern "C" int x5_python_raw_wide_args_v1(x5_python* p,const uint16_t* words,size_t count,void** result,x5_python_failure* failure) {
    return attempt(failure,[&] {
        if(!p || !p->bootstrap || !result || !PyGILState_Check() || count>PY_SSIZE_T_MAX || (count && !words))
            throw std::runtime_error("raw wide args outside interpreter owner");
        *result=nullptr;
        size_t n=0;
        while(n<count && words[n]!=0)++n;
        static const uint16_t empty=0;
        auto* raw=PyUnicode_FromKindAndData(PyUnicode_2BYTE_KIND,n?words:&empty,static_cast<Py_ssize_t>(n));
        if(!raw)throw py::error_already_set();
        auto value=py::reinterpret_steal<py::object>(raw);
        auto marker=py::reinterpret_borrow<py::module_>(p->bootstrap).attr("_Unicode");
        if(!PyType_Check(marker.ptr()) || !PyType_IsSubtype(reinterpret_cast<PyTypeObject*>(marker.ptr()),&PyUnicode_Type))
            throw std::runtime_error("raw wide args lost legacy Unicode marker");
        auto ctorArgs=py::make_tuple(value);
        auto* marked=PyUnicode_Type.tp_new(reinterpret_cast<PyTypeObject*>(marker.ptr()),ctorArgs.ptr(),nullptr);
        if(!marked)throw py::error_already_set();
        auto unicode=py::reinterpret_steal<py::object>(marked);
        *result=py::make_tuple(py::make_tuple(unicode)).release().ptr();
    });
}
extern "C" void x5_map_release_args_v1(void *args){ Py_DECREF(static_cast<PyObject*>(args)); }




extern "C" int x5_python_invoke_sdk_v1(x5_python *p,const char *module,const char *member,void *args,int kind,int *called,int *written,int32_t *out,int32_t **values,size_t *count,x5_python_failure *f) {
    return callback(p,f,[&]{
        if (!p || !PyGILState_Check()) throw std::runtime_error("map callback outside initialized interpreter");
        auto target=py::reinterpret_borrow<py::module_>(p->bootstrap).attr("sdk_module")(module,true);
        if(target.is_none())return;
        PyObject *raw{};
        int found=PyObject_GetOptionalAttrString(target.ptr(),member,&raw);
        if(found<0)throw py::error_already_set();
        if(!found)return;
        auto function=py::reinterpret_steal<py::object>(raw);
        if((kind==X5_PY_WIDE || kind==X5_PY_RAW_WIDE) && !PyCallable_Check(raw))return;
        auto *value=args?PyObject_CallObject(function.ptr(),static_cast<PyObject*>(args)):PyObject_CallNoArgs(function.ptr());
        if(!value){*called=-1;throw py::error_already_set();}
        auto result=py::reinterpret_steal<py::object>(value);
        *called=1;
        if(kind==X5_PY_SCALAR && PyLong_Check(value)){*out=result.cast<int32_t>();*written=1;}
        auto storeUnits=[&](const std::vector<int32_t>& units){
            if(!units.empty()) {
                auto *buffer=static_cast<int32_t*>(std::malloc(units.size()*sizeof(int32_t)));
                if(!buffer)throw std::bad_alloc{};
                std::copy(units.begin(),units.end(),buffer);*values=buffer;
            }
            *count=units.size();*written=1;
        };
        if(kind==X5_PY_RAW_WIDE) {
            auto narrow=py::reinterpret_borrow<py::module_>(p->bootstrap).attr("_NarrowText");
            if(!PyType_Check(narrow.ptr()))throw std::runtime_error("raw wide result lost byte-carrier type");
            if(PyBytes_Check(value) || PyObject_TypeCheck(value,reinterpret_cast<PyTypeObject*>(narrow.ptr())))
                throw std::runtime_error("unqualified MSVCR71 locale-dependent narrow result");
            if(!PyUnicode_Check(value))return;



            std::vector<int32_t> units;
            const auto length=PyUnicode_GET_LENGTH(value);
            const auto unicodeKind=PyUnicode_KIND(value);
            const auto* unicodeData=PyUnicode_DATA(value);
            for(Py_ssize_t i=0;i<length;++i) {
                Py_UCS4 cp=PyUnicode_READ(unicodeKind,unicodeData,i);
                if(cp==0)break;
                if(cp<=0xffff)units.push_back(static_cast<int32_t>(cp));
                else if(cp<=0x10ffff) {
                    cp-=0x10000;
                    units.push_back(static_cast<int32_t>(0xd800+(cp>>10)));
                    units.push_back(static_cast<int32_t>(0xdc00+(cp&0x3ff)));
                } else throw std::runtime_error("invalid Python Unicode code point");
            }
            storeUnits(units);
            return;
        }
        if(kind==X5_PY_WIDE && (PyUnicode_Check(value) || PyBytes_Check(value))) {


            std::vector<int32_t> units;
            if(PyBytes_Check(value)) {
                const auto *bytes=reinterpret_cast<const unsigned char*>(PyBytes_AS_STRING(value));
                for(Py_ssize_t i=0;i<PyBytes_GET_SIZE(value) && bytes[i];++i)units.push_back(bytes[i]);
            } else {
                const auto n=PyUnicode_GET_LENGTH(value);
                auto read=[&](Py_ssize_t i){return PyUnicode_READ(PyUnicode_KIND(value),PyUnicode_DATA(value),i);};
                for(Py_ssize_t i=0;i<n;++i) {
                    auto cp=read(i);
                    if(!cp)break;
                    if(cp>=0xd800 && cp<=0xdbff && i+1<n) {
                        auto low=read(i+1);
                        if(low>=0xdc00 && low<=0xdfff){cp=0x10000+((cp-0xd800)<<10)+(low-0xdc00);++i;}
                    }
                    if(cp>=0xd800 && cp<=0xdfff)throw std::runtime_error("unpaired surrogate in Python wide result");
                    units.push_back(static_cast<int32_t>(cp));
                }
            }
            storeUnits(units);
        }
        if(kind==X5_PY_NARROW) {


            auto types=py::reinterpret_borrow<py::module_>(p->bootstrap);
            py::object bytes=result;
            if(py::isinstance(result,types.attr("_NarrowText")))bytes=result.attr("encode")("latin_1");
            else if(PyUnicode_Check(value) && !py::isinstance(result,types.attr("_Unicode")))bytes=result.attr("encode")("utf-8");
            if(!PyBytes_Check(bytes.ptr()))return;
            const auto *text=reinterpret_cast<const unsigned char*>(PyBytes_AS_STRING(bytes.ptr()));
            std::vector<int32_t> units;
            for(Py_ssize_t i=0;i<PyBytes_GET_SIZE(bytes.ptr()) && text[i];++i)units.push_back(text[i]);
            storeUnits(units);
            return;
        }
        if(kind==X5_PY_FLOATS && PySequence_Check(value)) {

            std::vector<int32_t> bits;
            for(Py_ssize_t i=0;;++i){
                const auto n=PySequence_Size(value);
                if(n<0)throw py::error_already_set();
                if(i>=n)break;
                auto item=py::reinterpret_steal<py::object>(PySequence_GetItem(value,i));
                if(!item)throw py::error_already_set();
                const auto number=static_cast<float>(PyFloat_AsDouble(item.ptr()));
                if(PyErr_Occurred())throw py::error_already_set();
                int32_t word;std::memcpy(&word,&number,sizeof(word));
                bits.push_back(word);
            }
            storeUnits(bits);
        }
        if((kind==X5_PY_VECTOR || kind==X5_PY_BYTES) && PySequence_Check(value)) {


            std::vector<int32_t> integers;
            for(Py_ssize_t i=0;;++i){
                const auto n=PySequence_Size(value);
                if(n<0)throw py::error_already_set();
                if(i>=n)break;
                auto item=py::reinterpret_steal<py::object>(PySequence_GetItem(value,i));
                if(!item)throw py::error_already_set();


                auto *number=Py_TYPE(item.ptr())->tp_as_number;
                if(!PyLong_Check(item.ptr()) && (!number || !number->nb_int))
                    throw std::runtime_error("map sequence component requires a number with __int__");
                auto integer=py::reinterpret_steal<py::object>(PyNumber_Long(item.ptr()));
                if(!integer)throw py::error_already_set();
                integers.push_back(integer.cast<int32_t>());
            }
            storeUnits(integers);
        }
    });
}

extern "C" int x5_python_module_exists_v1(x5_python *p,const char *module,int load,int *found,x5_python_failure *f) {
    return attempt(f,[&]{
        if (!p || !PyGILState_Check()) throw std::runtime_error("module query outside initialized interpreter");
        auto loader=py::reinterpret_borrow<py::module_>(p->bootstrap);
        *found=!loader.attr("sdk_module")(module,load!=0,true).is_none();
    });
}

extern "C" int x5_python_map_bind_v1(x5_python *p,uintptr_t owner,x5_python_failure *f){
    return attempt(f,[&]{
        auto loader=py::reinterpret_borrow<py::module_>(p->bootstrap);
        auto thread=std::this_thread::get_id();
        auto request=py::cpp_function([thread,owner]{
            if(std::this_thread::get_id()!=thread)throw std::runtime_error("map manager off owner thread");
            x5abi::HostCallback host;
            if(!x5_go_map_default(owner))throw std::runtime_error("allowDefaultImpl outside an SDK callback");
        });
        auto write=py::cpp_function([thread,owner](bool error,py::bytes raw){
            if(std::this_thread::get_id()!=thread)throw std::runtime_error("Python log off owner thread");
            char *data{};Py_ssize_t n{};
            if(PyBytes_AsStringAndSize(raw.ptr(),&data,&n)<0) throw py::error_already_set();
            char *message=nullptr;int ok;
            {x5abi::HostCallback host;ok=x5_python_log(owner,error,data,static_cast<size_t>(n),&message);}
            std::unique_ptr<char,decltype(&std::free)> owned(message,std::free);
            if(!ok)throw std::runtime_error(message?message:"Python log failed");
        });
        auto native=py::reinterpret_borrow<py::module_>(p->module);
        native.def("NiTextOut",[thread,owner](const std::string& msg){
            if(std::this_thread::get_id()!=thread || msg.find('\0')!=std::string::npos)throw std::runtime_error("invalid Python map progress");
            x5abi::HostCallback host;
            if(!x5_go_progress_text(owner,const_cast<char*>(msg.c_str())))throw std::runtime_error("map progress outside the active session");
        });
        loader.attr("bind_map_manager")(py::reinterpret_borrow<py::object>(p->module),request,write);
    });
}



struct script_source : x5_python_source {
    script_source() : x5_python_source{} {}
    ~script_source() { std::free(origin); std::free(data); std::free(failure); }
};
extern "C" int x5_python_bind_v1(x5_python *p,uintptr_t resolver,const char *documents,const char *cache,const char *fingerprint,x5_python_failure *f) {
    return attempt(f,[&]{
        auto module=py::reinterpret_borrow<py::module_>(p->bootstrap);
        module.attr("bind_script_cache")(py::str(cache),py::str(fingerprint));
        auto owner = std::this_thread::get_id();
        auto source=py::cpp_function([resolver,owner](std::string name) -> py::object {
            if (std::this_thread::get_id()!=owner) throw std::runtime_error("Python VFS requires its SDK owner thread");
            script_source result;
            int status;
            {
                x5abi::HostCallback host;
                status=x5_go_python_source(resolver,name.data(),&result);
            }
            if(status<0) throw std::runtime_error(result.failure ? result.failure : "Python VFS read failed");
            if(!status) return py::none();
            return py::make_tuple(result.origin,py::bytes(static_cast<const char*>(result.data),result.size));
        });
        module.attr("bind")(std::move(source),py::str(documents));
    });
}
extern "C" int x5_python_import_v1(x5_python *p,const char *name,x5_python_failure *f) {
    return attempt(f,[&]{py::reinterpret_borrow<py::module_>(p->bootstrap).attr("import_game")(name);});
}

extern "C" int x5_python_text_bind_v1(x5_python *p,uintptr_t token,x5_python_failure *f) {
    return attempt(f,[&]{
        auto owner=std::this_thread::get_id();
        auto callback=py::cpp_function([token,owner](std::string key,py::tuple args,bool symbol){
            if(std::this_thread::get_id()!=owner) throw std::runtime_error("translation requires SDK owner thread");
            char *result=nullptr; int ok;
            std::vector<x5_pytext_arg> values;values.reserve(args.size());
            for(auto item:args){
                auto *obj=item.ptr();x5_pytext_arg a{};
                if(PyLong_Check(obj)){
                    auto number=PyLong_AsLongLong(obj);
                    if(PyErr_Occurred())throw py::error_already_set();
                    if(number<INT32_MIN || number>INT32_MAX)throw std::runtime_error("translation integer exceeds int32");
                    a.kind=X5_TX_INT;a.number=static_cast<int32_t>(number);
                }else if(PyUnicode_Check(obj)){
                    Py_ssize_t n{};a.text=PyUnicode_AsUTF8AndSize(obj,&n);
                    if(!a.text)throw py::error_already_set();
                    if(std::memchr(a.text,0,n))throw std::runtime_error("NUL inside translation argument");
                    a.kind=X5_TX_STR;a.size=n;
                }else if(PyFloat_Check(obj)){
                    double value=PyFloat_AS_DOUBLE(obj);
                    if(!std::isfinite(value) || std::abs(value)>std::numeric_limits<float>::max())
                        throw std::runtime_error("translation float exceeds finite float32 range");
                    a.kind=X5_TX_FLOAT;a.real=static_cast<float>(value);
                }else throw std::runtime_error("unsupported Python translation argument");
                values.push_back(a);
            }
            { x5abi::HostCallback host; ok=x5_go_python_text(token,key.data(),values.data(),values.size(),symbol,&result); }
            std::unique_ptr<char,decltype(&std::free)> owned(result,std::free);
            if(!ok) throw std::runtime_error(result ? result : "game text lookup failed");
            return py::str(result);
        });
        auto object = py::cpp_function([token,owner](std::string key,bool raw,int32_t form){
            if(std::this_thread::get_id()!=owner) throw std::runtime_error("object text requires SDK owner thread");
            char *result=nullptr;
            int ok;
            { x5abi::HostCallback host; ok=x5_go_python_object_text(token,key.data(),raw,form,&result); }
            std::unique_ptr<char,decltype(&std::free)> owned(result,std::free);
            if(!ok) throw std::runtime_error(result ? result : "object text lookup failed");
            return py::str(result);
        });
        py::reinterpret_borrow<py::module_>(p->bootstrap).attr("bind_translation")(
            py::reinterpret_borrow<py::module_>(p->module),std::move(callback),std::move(object));
    });
}
extern "C" int x5_python_text_read_v1(x5_python *,const char *module,const char *instance,const char *key,x5_pytext_arg *args,size_t size,char **out,x5_python_failure *f) {
    return attempt(f,[&]{
        auto modules=py::reinterpret_borrow<py::dict>(PyImport_GetModuleDict());
        py::tuple values(size);
        for(size_t i=0;i<size;i++){
            const auto &a=args[i];
            if(a.kind==X5_TX_STR)values[i]=py::str(a.text,a.size);
            else if(a.kind==X5_TX_INT)values[i]=py::int_(a.number);
            else if(a.kind==X5_TX_FLOAT)values[i]=py::float_(a.real);
            else throw std::runtime_error("unknown translated input type");
        }
        auto value=modules[module].attr(instance).attr("getText")(py::str(key),values);
        if(!PyUnicode_Check(value.ptr())) throw std::runtime_error("translated value is not Unicode");
        const char *utf8=PyUnicode_AsUTF8(value.ptr());
        if(!utf8) throw py::error_already_set();
        *out=::strdup(utf8);
        if(!*out) throw std::bad_alloc();
    });
}

extern "C" int x5_python_profile_v1(x5_python *p,const char *data,uintptr_t token,x5_python_failure *f) {
    return attempt(f,[&]{
        py::reinterpret_borrow<py::module_>(p->bootstrap).attr("bind_user_profile")(
            py::reinterpret_borrow<py::module_>(p->module),py::str(data));
        x5_publish_profile_readers(p->module,p->bootstrap,token);
    });
}
extern "C" int x5_python_scalar_v1(x5_python *p,const char *module,const char *member,
                                  const int64_t *args,size_t count,char **out,x5_python_failure *f) {
    return attempt(f,[&]{
        py::tuple values(count);
        for(size_t i=0;i<count;++i) values[i]=py::int_(args[i]);
        auto value=py::reinterpret_borrow<py::module_>(p->bootstrap).attr("read_scalar")(module,member,values);
        const char *utf8=PyUnicode_AsUTF8(value.ptr());
        if(!utf8) throw py::error_already_set();
        *out=::strdup(utf8);
        if(!*out) throw std::bad_alloc();
    });
}

namespace {
x5_gfc_arg ui_atom(x5_python *p,py::handle item,std::list<x5_gfc_plot> &plots) {
    x5_gfc_arg arg{};
    if(item.is_none()) return arg;
    auto obj=item.ptr();
    if(PyMemoryView_Check(obj)){
        auto *view=PyMemoryView_GET_BUFFER(obj);
        if(!view->readonly || view->itemsize!=1 || view->ndim!=1 || !PyBuffer_IsContiguous(view,'C'))
            throw std::runtime_error("GFC binary source must be a contiguous immutable byte view");
        arg.kind=X5_UI_BYTES;arg.text=static_cast<const char*>(view->buf);arg.size=static_cast<size_t>(view->len);return arg;
    }
    if(PyBool_Check(obj)){arg.kind=X5_UI_BOOL;arg.n=obj==Py_True;return arg;}
    if(PyFloat_Check(obj)){arg.kind=X5_UI_FLOAT;arg.real=PyFloat_AsDouble(obj);return arg;}
    if(PyIndex_Check(obj)){
        auto n=PyLong_AsLongLong(obj);
        if(PyErr_Occurred()) throw py::error_already_set();
        if(n<INT32_MIN || n>UINT32_MAX) throw std::runtime_error("GFC integer outside its native 32-bit range");
        if(n>INT32_MAX) {arg.kind=X5_UI_UINT;arg.n=static_cast<int32_t>(n);return arg;}
        arg.kind=X5_UI_INT;arg.n=static_cast<int32_t>(n);return arg;
    }
    Py_ssize_t len{};
    if(PyUnicode_Check(obj)){
        arg.text=PyUnicode_AsUTF8AndSize(obj,&len);
        if(!arg.text) throw py::error_already_set();
    } else if(PyBytes_Check(obj)){
        len=PyBytes_GET_SIZE(obj);arg.text=PyBytes_AS_STRING(obj);
        if(std::any_of(arg.text,arg.text+len,[](unsigned char c){return c>127;}))
            throw std::runtime_error("unqualified GFC narrow character encoding");
    } else {
        x5_gfc_plot plot{};
        if(!x5_read_gfc_plot(obj,p->provider,p->base,plot))
            throw std::runtime_error("unsupported GFC argument type");

        arg.kind=X5_UI_PLOT;
        arg.text=reinterpret_cast<const char*>(&plots.emplace_back(plot));
        return arg;
    }
    arg.kind=X5_UI_TEXT;arg.size=static_cast<size_t>(len);return arg;
}
}
extern "C" int x5_python_tabs_bind_v1(x5_python *p,uintptr_t token,const char *names,const char *screen_names,x5_python_failure *f) {
    return attempt(f,[&]{
        auto owner=std::this_thread::get_id();


        auto bridge_error=py::reinterpret_steal<py::object>(PyErr_NewException("CvPythonExtensions._GFCBridgeError",PyExc_RuntimeError,nullptr));
        if(!bridge_error)throw py::error_already_set();
        py::reinterpret_borrow<py::module_>(p->bootstrap).attr("_GFCBridgeError")=std::move(bridge_error);
        auto invoke=py::cpp_function([p,token,owner](uint64_t id,std::string name,py::tuple args) -> py::object {
            try {
            if(std::this_thread::get_id()!=owner) throw std::runtime_error("GFC mutation requires its SDK owner thread");
            std::vector<x5_gfc_arg> values;
            std::vector<std::vector<x5_gfc_arg>> lists;
            std::list<x5_gfc_plot> plots;
            for(auto value:args){
                if(!PyTuple_Check(value.ptr()) && !PyList_Check(value.ptr())) {values.push_back(ui_atom(p,value,plots));continue;}
                auto &rows=lists.emplace_back();
                for(auto row:py::reinterpret_borrow<py::sequence>(value)) rows.push_back(ui_atom(p,row,plots));
                x5_gfc_arg field{};field.kind=X5_UI_ROWS;field.size=rows.size();field.rows=rows.data();values.push_back(field);
            }
            uint64_t result{};double real{};char *detail=nullptr,*text=nullptr;int ok;
            {x5abi::HostCallback host;ok=x5_go_tabs(token,id,name.data(),values.data(),values.size(),&result,&real,&text,&detail);}
            std::unique_ptr<char,decltype(&std::free)> owned_text(text,std::free);
            std::unique_ptr<char,decltype(&std::free)> cleanup(detail,std::free);
            if(!ok) throw std::runtime_error(detail?detail:"GFC call failed");
            if(text) return py::str(text,result);
            if(name=="getValue" || name=="getRadioValue")
                return py::float_(real);
            return name=="getActiveTab" || name=="getDropDownSelection" || name.rfind("screen.",0)==0 ? py::int_(static_cast<int64_t>(result)) : py::int_(result);
            } catch(const std::exception &error) {
                auto type=py::reinterpret_borrow<py::module_>(p->bootstrap).attr("_GFCBridgeError");
                PyErr_SetString(type.ptr(),error.what());
                throw py::error_already_set();
            }
        });
        py::reinterpret_borrow<py::module_>(p->bootstrap).attr("bind_tabs")(
            py::reinterpret_borrow<py::module_>(p->module),names,screen_names,std::move(invoke));
    });
}

extern "C" int x5_python_view_bind_v1(x5_python *p,uintptr_t token,x5_python_failure *f) {
    return attempt(f,[&]{
        x5_bind_event_popups(p->module,p->bootstrap,token);
        const auto thread=std::this_thread::get_id();
        py::reinterpret_borrow<py::module_>(p->bootstrap).attr("_input_key_down") =
            py::cpp_function([token,thread](int32_t key, uint32_t modifier) {
                if(std::this_thread::get_id()!=thread) throw std::runtime_error("key read off Python owner");
                x5abi::HostCallback host;
                int state=x5_script_key_down(token,key,modifier);
                if(state<0) throw std::runtime_error("retired Python input");
                return state!=0;
            });
        auto read=py::cpp_function([token,thread]{
            if(std::this_thread::get_id()!=thread) throw std::runtime_error("view read off Python owner");
            x5_view view{};
            { x5abi::HostCallback host; if(!x5_script_view(token,&view)) throw std::runtime_error("retired Python view"); }
            return py::make_tuple(view.zoom,view.turn,view.pitch,view.visibility,
                                  bool(view.no_tech_splash),view.city_tab,bool(view.globe),bool(view.main_menu));
        });
        struct CameraZoomBorrow {
            uintptr_t token{};
            std::thread::id owner;
            explicit CameraZoomBorrow(std::thread::id thread):owner(thread) {}
            CameraZoomBorrow(const CameraZoomBorrow&)=delete;
            CameraZoomBorrow& operator=(const CameraZoomBorrow&)=delete;
            ~CameraZoomBorrow() noexcept {
                if(!token) return;
                if(std::this_thread::get_id()!=owner)
                    terminal("camera binding release off Python owner thread");


                x5abi::HostCallback host;
                x5_script_release_camera_zoom(token);
            }
        };
        auto borrowCameraZoom=py::cpp_function([token,thread] {
            if(std::this_thread::get_id()!=thread)
                throw std::runtime_error("camera borrow off Python owner");
            auto borrowed=std::make_shared<CameraZoomBorrow>(thread);
            char *detail=nullptr;int ok;
            {x5abi::HostCallback host;ok=x5_script_borrow_camera_zoom(token,&borrowed->token,&detail);}
            std::unique_ptr<char,decltype(&std::free)> error(detail,std::free);
            if(!ok)throw std::runtime_error(detail?detail:"camera borrow failed");
            return py::cpp_function([borrowed,thread](float value) {
                if(std::this_thread::get_id()!=thread)
                    throw std::runtime_error("camera zoom off Python owner");
                char *detail=nullptr;int ok;
                {x5abi::HostCallback host;ok=x5_script_camera_zoom(borrowed->token,value,&detail);}
                std::unique_ptr<char,decltype(&std::free)> error(detail,std::free);
                if(!ok)throw std::runtime_error(detail?detail:"camera zoom failed");
            });
        });
        auto focusCity=py::cpp_function([token,thread](int32_t city,int32_t building){
            if(std::this_thread::get_id()!=thread)throw std::runtime_error("city focus off Python owner");
            char *detail=nullptr;int ok;
            {x5abi::HostCallback host;ok=x5_script_focus_city(token,city,building,&detail);}
            std::unique_ptr<char,decltype(&std::free)> error(detail,std::free);
            if(!ok)throw std::runtime_error(detail?detail:"city focus failed");
        });
        auto globeLayers=py::cpp_function([token,thread]() {
            if(std::this_thread::get_id()!=thread) throw std::runtime_error("globe registry off Python owner");
            char *value=nullptr,*error=nullptr; int ok;
            {x5abi::HostCallback host;ok=x5_script_globe_layers(token,&value,&error);}
            std::unique_ptr<char,decltype(&std::free)> bytes(value,std::free),detail(error,std::free);
            if(!ok)throw std::runtime_error(error?error:"globe registry unavailable");
            return py::str(value);
        });
        auto optionName=py::cpp_function([token,thread](int32_t layer,int32_t option) {
            if(std::this_thread::get_id()!=thread) throw std::runtime_error("globe option off Python owner");
            char *value=nullptr,*error=nullptr; size_t length=0; int ok;
            {x5abi::HostCallback host;ok=x5_script_globe_option_name(token,layer,option,&value,&length,&error);}
            std::unique_ptr<char,decltype(&std::free)> bytes(value,std::free),detail(error,std::free);
            if(!ok)throw std::runtime_error(error?error:"globe option name unavailable");
            return py::str(value,length);
        });
        py::reinterpret_borrow<py::module_>(p->bootstrap).attr("bind_globe")(
            py::reinterpret_borrow<py::module_>(p->module),std::move(globeLayers),std::move(optionName));
        auto showInterface=py::cpp_function([token,thread](int32_t value){
            if(std::this_thread::get_id()!=thread)throw std::runtime_error("visibility write off Python owner");
            x5abi::HostCallback host;
            if(!x5_script_set_visibility(token,value))throw std::runtime_error("retired interface visibility receiver");
        });
        auto cityTab=py::cpp_function([token,thread](int32_t value){
            if(std::this_thread::get_id()!=thread)throw std::runtime_error("city tab off Python owner");
            x5abi::HostCallback host;
            if(!x5_script_set_city_tab(token,value))throw std::runtime_error("city tab receiver retired");
        });
        auto selectionReady=py::cpp_function([token,thread](bool value){
            if(std::this_thread::get_id()!=thread) throw std::runtime_error("selection audio off Python owner");
            x5abi::HostCallback host;
            if(!x5_script_selection_ready(token,value)) throw std::runtime_error("selection audio receiver failed");
        });
        auto audioCall=[token,thread](int op,int32_t id,int32_t ordinal=0,float x=0,float y=0,float z=0){
            if(std::this_thread::get_id()!=thread)throw std::runtime_error("audio binding off Python owner");
            int32_t result{};char *error=nullptr;int ok;
            {x5abi::HostCallback host;ok=x5_script_audio(token,op,id,ordinal,x,y,z,&result,&error);}
            std::unique_ptr<char,decltype(&std::free)> owned(error,std::free);
            if(!ok)throw std::runtime_error(error?error:"audio command failed");
            return result;
        };
        py::dict sound;
        sound["play2"]=py::cpp_function([audioCall](int32_t ordinal){
            return audioCall(X5_AUDIO_PLAY2,0,ordinal);
        });
        sound["play3"]=py::cpp_function([audioCall](int32_t ordinal,float x,float y,float z){
            return audioCall(X5_AUDIO_PLAY3,0,ordinal,x,y,z);
        });
        sound["is2"]=py::cpp_function([audioCall](int32_t id,int32_t ordinal){
            return audioCall(X5_AUDIO_IS2,id,ordinal)!=0;
        });
        sound["is3"]=py::cpp_function([audioCall](int32_t id,int32_t ordinal){
            return audioCall(X5_AUDIO_IS3,id,ordinal)!=0;
        });
        sound["volume"]=py::cpp_function([audioCall](int32_t id,float gain){
            audioCall(X5_AUDIO_VOLUME,id,0,gain);
        });
        sound["position"]=py::cpp_function([audioCall](int32_t id,float x,float y,float z){
            audioCall(X5_AUDIO_POSITION,id,0,x,y,z);
        });
        sound["destroy"]=py::cpp_function([audioCall](int32_t id){audioCall(X5_AUDIO_DESTROY,id);});
        auto soundtrack=py::cpp_function([token,thread](int32_t ordinal){
            if(std::this_thread::get_id()!=thread)throw std::runtime_error("soundtrack off Python owner");
            char *error=nullptr;
            int ok;
            {x5abi::HostCallback host;ok=x5_script_soundtrack(token,ordinal,&error);}
            std::unique_ptr<char,decltype(&std::free)> owned(error,std::free);
            if(!ok)throw std::runtime_error(error?error:"soundtrack command failed");
        });
        auto narrow=py::cpp_function([token,thread](std::string text){
            if(std::this_thread::get_id()!=thread)throw std::runtime_error("message encoding off Python owner");
            if(text.find(char(0))!=text.npos)throw py::value_error("NUL in game message asset");
            char *result=nullptr,*error=nullptr;int ok;
            {x5abi::HostCallback host;ok=x5_script_narrow(token,text.data(),&result,&error);}
            std::unique_ptr<char,decltype(&std::free)> bytes(result,std::free),detail(error,std::free);
            if(!ok)throw std::runtime_error(error?error:"game message encoding failed");
            return py::bytes(result);
        });
        py::reinterpret_borrow<py::module_>(p->bootstrap).attr("bind_view")(
            py::reinterpret_borrow<py::module_>(p->module),std::move(read),std::move(selectionReady),std::move(sound),std::move(narrow),std::move(cityTab),std::move(focusCity),std::move(showInterface),std::move(borrowCameraZoom),std::move(soundtrack));
        auto help=py::cpp_function([token,thread](){
            if(std::this_thread::get_id()!=thread)throw std::runtime_error("HUD help off Python owner");
            int32_t fields[4]{};char *body=nullptr,*error=nullptr;int kind;
            {x5abi::HostCallback host;kind=x5_script_help(token,&body,fields,&error);}
            std::unique_ptr<char,decltype(&std::free)> owned(body,std::free),detail(error,std::free);
            if(!kind)throw std::runtime_error(error?error:"HUD help unavailable");
            py::object args=py::none();
            if(kind==2)args=py::make_tuple(fields[0],fields[1],fields[2],fields[3]!=0);
            return py::make_tuple(py::str(body),args);
        });
        auto measure=py::cpp_function([token,thread](py::object source){
            if(std::this_thread::get_id()!=thread)throw std::runtime_error("text measurement off Python owner");
            Py_ssize_t n{};
            const char *text{};
            if(PyUnicode_Check(source.ptr())) text=PyUnicode_AsUTF8AndSize(source.ptr(),&n);
            else if(PyBytes_Check(source.ptr())) {
                text=PyBytes_AS_STRING(source.ptr());
                n=PyBytes_GET_SIZE(source.ptr());
            } else throw py::type_error("text measurement requires a string");
            if(!text)throw py::error_already_set();
            int32_t result{};char *error=nullptr;int ok;
            {x5abi::HostCallback host;ok=x5_script_text_width(token,const_cast<char*>(text),n,&result,&error);}
            std::unique_ptr<char,decltype(&std::free)> detail(error,std::free);
            if(!ok)throw std::runtime_error(error?error:"text measurement failed");
            return result;
        });
        auto hud=py::cpp_function([token,thread](std::string name,int32_t index,int32_t extra){
            if(std::this_thread::get_id()!=thread)throw std::runtime_error("HUD read off Python owner");
            int32_t a{},b{};char* error=nullptr;int ok;
            {x5abi::HostCallback host;ok=x5_script_hud_query(token,name.data(),index,extra,&a,&b,&error);}
            std::unique_ptr<char,decltype(&std::free)> detail(error,std::free);
            if(!ok)throw std::runtime_error(error?error:"HUD read failed");
            return py::make_tuple(a,b);
        },py::arg("name"),py::arg("index")=0,py::arg("extra")=0);
        py::reinterpret_borrow<py::module_>(p->bootstrap).attr("bind_hud_queries")(
            py::reinterpret_borrow<py::module_>(p->module),std::move(hud),std::move(measure),std::move(help));
        x5_bind_signs(p->module,p->bootstrap,token,p->provider,p->base);
    });
}

extern "C" int x5_python_application_streams_v1(x5_python *p,int install,x5_python_failure *failure) {
    return attempt(failure,[&]{
        py::reinterpret_borrow<py::module_>(p->bootstrap).attr(install?"start_application":"end_application")(
            py::reinterpret_borrow<py::module_>(p->module));
    });
}
extern "C" int x5_python_error_popup_v1(x5_python *p,const char *text,x5_python_failure *f) {
    return callback(p,f,[&]{
        py::reinterpret_borrow<py::module_>(p->bootstrap).attr("script_error_popup")(
            py::reinterpret_borrow<py::module_>(p->module),py::str(text));
    });
}
extern "C" int x5_python_gfc_dispatch_v3(x5_python* p,const char* module,const char* function,const char* payload,
                                         int shape,int32_t value,double real,const char* text,size_t length,x5_python_failure* f) {
    return callback(p,f,[&] {
        auto modules=py::reinterpret_borrow<py::dict>(PyImport_GetModuleDict());
        auto target=modules[module].attr(function);
        py::object event=py::str(payload);
        if(text) {
            auto types=py::reinterpret_borrow<py::module_>(p->bootstrap);
            auto wide=types.attr("_Unicode")(py::str(text,length));
            auto narrow=types.attr("_NarrowText")(event.attr("encode")("latin_1"));
            event=py::make_tuple(std::move(wide),std::move(narrow));
        } else {
            if(shape==X5_TAB_SECTION_ID || shape==X5_TAB_SECTION_VALUE_ID || shape==X5_TAB_FLOAT_ID) {
                auto types=py::reinterpret_borrow<py::module_>(p->bootstrap);
                event=types.attr("_NarrowText")(event.attr("encode")("latin_1"));
            }
            if(shape==X5_TAB_SECTION_ID) event=py::make_tuple(std::move(event));
            else if(shape==X5_TAB_FLOAT_ID) event=py::make_tuple(py::float_(real),std::move(event));
            else if(shape==X5_TAB_VALUE_ID || shape==X5_TAB_SECTION_VALUE_ID)
                event=py::make_tuple(py::int_(value),std::move(event));
        }
        target(std::move(event));
    });
}

extern "C" int x5_screen_notify_v1(x5_python *p,const int32_t *values,const char *function,
                                   int32_t *answer,x5_python_failure *failure) {
    return callback(p,failure,[&]{
        auto mod=py::module_::import("CvScreensInterface");
        py::tuple fields(15);
        for(int i=0;i<15;i++){
            if(i==5) fields[i]=py::str(function);
            else fields[i]=py::int_(values[i]);
        }
        auto result=mod.attr("handleInput")(fields);

        *answer=PyLong_Check(result.ptr())?static_cast<int32_t>(PyLong_AsUnsignedLongMask(result.ptr())):0;
    });
}
extern "C" int x5_screen_closed_v1(x5_python *p,int32_t id,int toggle,x5_python_failure *failure) {
    return callback(p,failure,[&]{
        auto mod=py::module_::import("CvScreensInterface");
        if(toggle) mod.attr("toggleSetNoScreens")();
        else mod.attr("onClose")(py::make_tuple(id));
    });
}


extern "C" int x5_screen_link_v1(x5_python *p,const char *target,size_t length,x5_python_failure *failure) {
    return callback(p,failure,[&] {
        py::module_::import("CvScreensInterface").attr("linkToPedia")(py::make_tuple(py::str(target,length)));
    });
}

extern "C" int x5_contact_args_v1(int32_t comment,const x5_contact_arg *args,size_t count,
                                  void **result,x5_python_failure *f) {
    return attempt(f,[&]{
        if(!PyGILState_Check() || count>PY_SSIZE_T_MAX-2 || (count && !args))
            throw std::runtime_error("invalid Python contact arguments");
        py::tuple values(count+2);
        values[0]=py::int_(comment);
        values[1]=py::int_(count);
        for(size_t i=0;i<count;++i) {
            const auto &a=args[i];
            switch(a.kind) {
            case 5: values[i+2]=py::int_(a.number);break;
            case 7: values[i+2]=py::float_(a.real);break;
            case 9: values[i+2]=py::bytes(a.text,a.length);break;
            case 10: values[i+2]=py::str(a.text,a.length);break;
            default: throw std::runtime_error("unknown diplomacy argument type");
            }
        }
        *result=py::make_tuple(values).release().ptr();
    });
}
