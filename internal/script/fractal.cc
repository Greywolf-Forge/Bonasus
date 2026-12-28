//go:build bts319 && linux && amd64 && cgo



#include "../gamecore/environment.hpp"
#include "CvGameCoreDLL.h"
#include "CvFractal.h"
class CvGame;
#include <pybind11/pybind11.h>
#include "../gamecore/sdk_symbol.hpp"
#include <cstddef>
#include <algorithm>
#include <limits>
#include <vector>
#include <memory>
#include <mutex>
#include <stdexcept>
#include <string>
#include <thread>

namespace py=pybind11;
namespace {
template<class T> T entry(void *module,void *base,const char *name) {
    return x5abi::sdk_symbol<T>(module, base, name);
}
struct Storage {
    alignas(CvFractal) std::byte bytes[sizeof(CvFractal)];
    Storage *next{};
    CvFractal *object() {return reinterpret_cast<CvFractal*>(bytes);}
};
struct Engine {
    using Life=void(*)(CvFractal*);
    using Init=void(*)(CvFractal*,int,int,int,CvRandom&,int,CvFractal*,int,int);
    using Hinted=void(*)(CvFractal*,int,int,int,CvRandom&,unsigned char*,int,int,CvFractal*,int,int);
    Life construct,destroy,uninit;
    Init init;
    Hinted hinted;
    int (*height)(CvFractal*,int,int);
    int (*percent)(CvFractal*,int);
    void (*shuffle)(int*,int,CvRandom&);
    const std::type_info *rngType;
    CvGlobals *globals;
    CvGame* (*game)(CvGlobals*);
    const std::thread::id owner=std::this_thread::get_id();
    std::mutex mutex;
    Storage *retired{};
    Engine(void *mod,void *base):
        construct(entry<Life>(mod,base,"_ZN9CvFractalC1Ev")),
        destroy(entry<Life>(mod,base,"_ZN9CvFractalD1Ev")),
        uninit(entry<Life>(mod,base,"_ZN9CvFractal6uninitEv")),
        init(entry<Init>(mod,base,"_ZN9CvFractal8fracInitEiiiR8CvRandomiPS_ii")),
        hinted(entry<Hinted>(mod,base,"_ZN9CvFractal14fracInitHintedEiiiR8CvRandomPhiiPS_ii")),
        height(entry<decltype(height)>(mod,base,"_ZN9CvFractal9getHeightEii")),
        percent(entry<decltype(percent)>(mod,base,"_ZN9CvFractal20getHeightFromPercentEi")),
        shuffle(entry<decltype(shuffle)>(mod,base,"_Z12shuffleArrayPiiR8CvRandom")),
        rngType(entry<const std::type_info*>(mod,base,"_ZTI8CvRandom")),
        globals(entry<CvGlobals*>(mod,base,"gGlobals")),
        game(entry<decltype(game)>(mod,base,"_ZN9CvGlobals14getGamePointerEv")) {}
    void free(Storage *s) {
        x5abi::SDKScope sdk;
        destroy(s->object());
        delete s;
    }
    void check(const char *api="CyFractal") {
        if(std::this_thread::get_id()!=owner) throw std::runtime_error(std::string(api)+" requires the SDK owner thread");
        Storage *list;
        {std::lock_guard<std::mutex> lock(mutex);list=retired;retired=nullptr;}
        while(list){auto *next=list->next;free(list);list=next;}
    }
    void release(Storage *s) {
        if(std::this_thread::get_id()==owner){free(s);return;}


        std::lock_guard<std::mutex> lock(mutex);s->next=retired;retired=s;
    }
    ~Engine(){check();}
};
struct Shape {
    int x=0, y=0, xe=0, ye=0, latticeX=0, latticeY=0, smooth=0;
};
Shape shape(int x,int y,int grain,int xe,int ye) {
    if(xe<0) xe=CvFractal::DEFAULT_FRAC_X_EXP;
    if(ye<0) ye=CvFractal::DEFAULT_FRAC_Y_EXP;


    if(x<=0 || y<=0 || xe>21 || ye>21)
        throw std::runtime_error("CyFractal dimensions exceed the SDK division/shift range");
    const int lx=1<<xe,ly=1<<ye;
    if(int64_t(lx)*ly*100>std::numeric_limits<int>::max())
        throw std::runtime_error("CyFractal lattice exceeds the SDK percentile range");
    const int minimum=std::min(xe,ye);
    const auto diff=int64_t(minimum)-grain;
    if(diff>std::numeric_limits<int>::max()) throw std::runtime_error("CyFractal grain overflows the SDK");
    const int smooth=std::clamp(static_cast<int>(diff),0,minimum);
    if(smooth>7) throw std::runtime_error("CyFractal smoothing would produce a negative native shift");
    return {x,y,xe,ye,lx,ly,smooth};
}
template<class T> T& instance(py::handle raw,const std::type_info& native,bool owned) {
    auto *type=py::detail::get_type_info(native);
    if(!type || !raw || Py_TYPE(raw.ptr())!=type->type) throw std::runtime_error("wrong native map generator argument type");
    const auto holder=reinterpret_cast<py::detail::instance*>(raw.ptr())->get_value_and_holder(type);
    if(!holder.value_ptr() || !holder.instance_registered() || (owned && !holder.holder_constructed()))
        throw std::runtime_error("uninitialized native map generator argument");
    return *holder.value_ptr<T>();
}
std::vector<unsigned char> hintBytes(py::handle src,const Shape& sh,int flags) {
    if(!PyList_Check(src.ptr()) && !PyTuple_Check(src.ptr())) throw std::runtime_error("fractal hints require a list or tuple");
    auto seq=py::reinterpret_steal<py::object>(PySequence_Fast(src.ptr(),"fractal hints require a sequence"));
    if(!seq) throw py::error_already_set();
    const int width=(sh.latticeX>>sh.smooth)+((flags&CvFractal::FRAC_WRAP_X)?0:1);
    const int height=(sh.latticeY>>sh.smooth)+((flags&CvFractal::FRAC_WRAP_Y)?0:1);
    const auto n=PySequence_Fast_GET_SIZE(seq.ptr());
    if(n!=int64_t(width)*height) throw std::runtime_error("fractal hints differ from SDK lattice extent");
    std::vector<unsigned char> result;result.reserve(static_cast<size_t>(n));
    for(Py_ssize_t i=0;i<n;++i) {
        auto *v=PySequence_Fast_GET_ITEM(seq.ptr(),i);
        if(!PyLong_Check(v) || PyBool_Check(v)) throw std::runtime_error("fractal hint requires an integer byte");
        const auto b=PyLong_AsLong(v);
        if(PyErr_Occurred()) throw py::error_already_set();
        if(b<0 || b>255) throw std::runtime_error("fractal hint outside byte range");
        result.push_back(static_cast<unsigned char>(b));
    }
    return result;
}
struct Fractal {
    std::shared_ptr<Engine> engine;
    Storage *storage;
    Shape current;
    explicit Fractal(std::shared_ptr<Engine> e):engine(std::move(e)) {
        engine->check();
        auto s=std::make_unique<Storage>();
        x5abi::SDKScope sdk;
        engine->construct(s->object());
        storage=s.release();
    }
    ~Fractal(){engine->release(storage);}
    void init(const Shape& sh,int grain,CvRandom& rng,int flags,Fractal *rift,const std::vector<unsigned char>* hints) {
        if(rift && (rift==this || sh.latticeX<32 || rift->current.latticeX<(sh.latticeX/4)*3 || rift->current.latticeY<sh.latticeY))
            throw std::runtime_error("rift source cannot cover the native tectonic lookup and radius");
        x5abi::SDKScope sdk;
        if(!engine->game(engine->globals)) throw std::runtime_error("native fractal requires an active SDK game");

        auto *native=storage->object();
        current={};
        engine->uninit(native);
        if(hints)
            engine->hinted(native,sh.x,sh.y,grain,rng,const_cast<unsigned char*>(hints->data()),static_cast<int>(hints->size()),flags,nullptr,sh.xe,sh.ye);
        else
            engine->init(native,sh.x,sh.y,grain,rng,flags,rift?rift->storage->object():nullptr,sh.xe,sh.ye);
        current=sh;
    }
    Fractal(const Fractal&)=delete;
};
}


std::shared_ptr<void> x5_publish_fractal(PyObject *module,void *provider,void *base) {
    auto engine=std::make_shared<Engine>(provider,base);
    auto scope=py::reinterpret_borrow<py::module_>(module);
    auto klass=py::class_<Fractal>(scope,"CyFractal");
    klass.def(py::init([engine]{return std::make_unique<Fractal>(engine);}));
    auto self=[engine](py::handle raw)->Fractal& {engine->check();return instance<Fractal>(raw,typeid(Fractal),true);};
    auto rand=[engine](py::handle raw)->CvRandom& {return instance<CvRandom>(raw,*engine->rngType,false);};


    scope.def("shuffleList",[engine,rand](int count,py::handle rng,py::handle out){
        engine->check("shuffleList");
        if(count<0 || !PyList_Check(out.ptr()) || count>PyList_GET_SIZE(out.ptr()))
            throw std::runtime_error("shuffleList requires a list covering the requested count");
        auto& source=rand(rng);
        std::vector<int> values(count);
        {
            x5abi::SDKScope sdk;
            engine->shuffle(values.data(),count,source);
        }
        py::list result;
        for(int value:values) result.append(value);
        if(PyList_SetSlice(out.ptr(),0,count,result.ptr())<0) throw py::error_already_set();
    });
    constexpr int dx=CvFractal::DEFAULT_FRAC_X_EXP,dy=CvFractal::DEFAULT_FRAC_Y_EXP;
    klass.def("fracInit",[self,rand](py::handle raw,int x,int y,int grain,py::handle rng,int flags,int xe,int ye){
        auto& f=self(raw);f.init(shape(x,y,grain,xe,ye),grain,rand(rng),flags,nullptr,nullptr);
    },py::arg("x"),py::arg("y"),py::arg("grain"),py::arg("mapRand"),py::arg("flags"),py::arg("xExp")=dx,py::arg("yExp")=dy);
    klass.def("fracInitRifts",[self,rand](py::handle raw,int x,int y,int grain,py::handle rng,int flags,py::handle other,int xe,int ye){
        auto& f=self(raw);auto& rift=self(other);f.init(shape(x,y,grain,xe,ye),grain,rand(rng),flags,&rift,nullptr);
    },py::arg("x"),py::arg("y"),py::arg("grain"),py::arg("mapRand"),py::arg("flags"),py::arg("rifts"),py::arg("xExp")=dx,py::arg("yExp")=dy);
    klass.def("fracInitHints",[self,rand](py::handle raw,int x,int y,int grain,py::handle rng,int flags,py::handle sequence,int xe,int ye){
        auto& f=self(raw);auto& random=rand(rng);
        auto sh=shape(x,y,grain,xe,ye);auto hints=hintBytes(sequence,sh,flags);
        f.init(sh,grain,random,flags,nullptr,&hints);
    },py::arg("x"),py::arg("y"),py::arg("grain"),py::arg("mapRand"),py::arg("flags"),py::arg("hints"),py::arg("xExp")=dx,py::arg("yExp")=dy);
    klass.def("getHeight",[self](py::handle raw,int x,int y){
        auto& f=self(raw);
        if(x<0 || y<0 || x>=f.current.x || y>=f.current.y) throw std::runtime_error("fractal coordinates outside initialized SDK extent");
        x5abi::SDKScope sdk;return f.engine->height(f.storage->object(),x,y);
    });
    klass.def("getHeightFromPercent",[self](py::handle raw,int p){
        auto& f=self(raw);
        if(!f.current.x) throw std::runtime_error("fractal percentile without initialized lattice");
        x5abi::SDKScope sdk;return f.engine->percent(f.storage->object(),p);
    });
    py::dict flags;
#define X5_FRAC(v) flags[#v]=static_cast<int>(CvFractal::v)
    X5_FRAC(FRAC_WRAP_X);X5_FRAC(FRAC_WRAP_Y);X5_FRAC(FRAC_PERCENT);X5_FRAC(FRAC_POLAR);
    X5_FRAC(FRAC_CENTER_RIFT);X5_FRAC(FRAC_INVERT_HEIGHTS);X5_FRAC(DEFAULT_FRAC_X_EXP);X5_FRAC(DEFAULT_FRAC_Y_EXP);
#undef X5_FRAC
    klass.attr("FracVals")=py::module_::import("enum").attr("IntEnum")("FracVals",flags);
    return engine;
}
