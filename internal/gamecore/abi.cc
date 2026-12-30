//go:build linux && amd64 && cgo && bts319



#include "abi.h"
#include "image_mapping.hpp"
#include "environment.hpp"
#include <cassert>
#include <cfenv>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <memory>
#include <stdexcept>
#include <string>
#include <type_traits>
#include "x2_win32_compat.h"
using wchar = wchar_t;
using byte = unsigned char;
#include "FDataStreamBase.h"
#include "stream.hpp"
#include "CvRandom.h"
#if __has_include("x5_adapter_methods.inc")
#include "x5_adapter_methods.inc"
#endif

#if defined(X5_AND1091) != defined(X5_HOST_TAG_AND)
#error "Use the matching SDK adapter compilation profile"
#endif

namespace {
using x5abi::cw;
using x5abi::mxcsr;
using x5abi::Environment;
using x5abi::SDKScope;
void error_text(char *dest, size_t size, const char *message) {
    if (dest && size) std::snprintf(dest, size, "%s", message);
}
template<class Fn> int checked(char *err, size_t n, Fn fn) noexcept {
    try { fn(); return 0; }
    catch (const std::exception &e) { error_text(err,n,e.what()); }
    catch (...) { error_text(err,n,"unknown native exception"); }
    return -1;
}

struct Module {
    void *handle{}, *base{};
    ~Module() { if (handle) x5abi::close_image(handle); }
    template<class Fn> Fn symbol(const char *name, x5_file fd, x5_mapping &mapped) {
        void *address=x5abi::lookup(handle,name);
        if (!address) throw std::runtime_error(std::string("missing SDK export ")+name);
        void *origin=x5abi::image_base(address);
        if (!origin || (base && base!=origin))
            throw std::runtime_error("SDK symbol provider mismatch");
        if (!base) { mapped=mapping_for(address,fd); base=origin; }
        return reinterpret_cast<Fn>(address);
    }
};
}




class SDKStream final : public x5abi::Stream {
    uintptr_t token;
    SDKScope &scope;
    x5_fpu &fpu;
    const char *failure{};
    void unsupported() override { if (!failure) failure="unsupported SDK stream operation"; }
    void transfer(void *data, size_t n, bool writing, bool) override {
        if (failure) return;
        Environment sdk_environment;
        scope.host.restore();
        fpu.callback_cw=cw(); fpu.callback_mxcsr=mxcsr();
        if (x5GoTransfer(token,data,n,writing)) failure="Go stream callback failed";
    }
public:
    SDKStream(uintptr_t t, SDKScope &s, x5_fpu &f):token(t),scope(s),fpu(f){}
    void finish() const { if (failure) throw std::runtime_error(failure); }

};

struct x5_core {
    Module module;
    using ObjectCall = void(*)(void*);
    using StreamCall = void(*)(void*,FDataStreamBase*);
    using Seed = decltype(std::declval<CvRandom&>().getSeed())(*)(void*);
    ObjectCall construct{}, destroy{};
    StreamCall read{}, write{};
    Seed seed{};
    alignas(CvRandom) unsigned char object[sizeof(CvRandom)];
    bool live{};
    ~x5_core() { if (live) { SDKScope sdk; destroy(object); } }
};

extern "C" x5_core *x5_v1_open(x5_file fd,x5_mapping *mapped,char *err,size_t n) {
    x5_core *result=nullptr;
    checked(err,n,[&]{
        auto core=std::make_unique<x5_core>();
        auto &m=core->module;
        m.handle=open_pinned_image(fd,"_ZN8CvRandomC1Ev");
        core->construct=m.symbol<x5_core::ObjectCall>("_ZN8CvRandomC1Ev",fd,*mapped);
        core->destroy=m.symbol<x5_core::ObjectCall>("_ZN8CvRandomD1Ev",fd,*mapped);
        core->read=m.symbol<x5_core::StreamCall>("_ZN8CvRandom4readEP15FDataStreamBase",fd,*mapped);
        core->write=m.symbol<x5_core::StreamCall>("_ZN8CvRandom5writeEP15FDataStreamBase",fd,*mapped);
        core->seed=m.symbol<x5_core::Seed>("_ZN8CvRandom7getSeedEv",fd,*mapped);
        result=core.release();
    });
    return result;
}
extern "C" void *x5_v1_handle(x5_core *core) { return core->module.handle; }
extern "C" void *x5_v1_base(x5_core *core) { return core->module.base; }
extern "C" int x5_v1_random_create(x5_core *core,char *err,size_t n) {
    return checked(err,n,[&]{
        if (core->live) throw std::runtime_error("SDK random object already exists");
        SDKScope sdk; core->construct(core->object); core->live=true;
    });
}
extern "C" int x5_v1_random_seed(x5_core *core,uint32_t *out,char *err,size_t n) {
    return checked(err,n,[&]{
        if (!core->live) throw std::runtime_error("no live SDK random object");
        SDKScope sdk; *out=core->seed(core->object);
    });
}
static int stream_call(x5_core *core,x5_core::StreamCall op,uintptr_t handle,x5_fpu *f,
                       char *err,size_t n) {
    f->host_cw=cw(); f->host_mxcsr=mxcsr();
    int status=checked(err,n,[&]{
        if (!core->live) throw std::runtime_error("no live SDK random object");
        SDKScope sdk; f->sdk_cw=cw();
        SDKStream stream(handle,sdk,*f);
        op(core->object,&stream);
        stream.finish();
    });
    f->restored_cw=cw(); f->restored_mxcsr=mxcsr();
    return status;
}
extern "C" int x5_v1_random_read(x5_core *core,uintptr_t handle,x5_fpu *f,char *err,size_t n) {
    return stream_call(core,core->read,handle,f,err,n);
}
extern "C" int x5_v1_random_write(x5_core *core,uintptr_t handle,x5_fpu *f,char *err,size_t n) {
    return stream_call(core,core->write,handle,f,err,n);
}
extern "C" int x5_v1_close(x5_core *core,char *err,size_t n) {
    return checked(err,n,[&]{


        std::unique_ptr<x5_core> owner(core);
        if (core->live) { SDKScope sdk; core->destroy(core->object); core->live=false; }
        void *handle=core->module.handle;
        core->module.handle=nullptr;
        if (!x5abi::close_image(handle)) throw std::runtime_error("cannot unload SDK");
    });
}
#ifdef X5_MEASURE_BOUNDARY

extern "C" int x5_v1_random_seeds(x5_core *core,uint32_t *out,size_t count,char *err,size_t n) {
    return checked(err,n,[&]{
        if (!core->live || (!out && count)) throw std::runtime_error("invalid SDK random sample batch");
        SDKScope sdk;
        for (size_t i=0;i<count;++i) out[i]=core->seed(core->object);
    });
}
#endif
