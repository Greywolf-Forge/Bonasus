//go:build bts319 && linux && amd64 && cgo

#include "signs.h"
#include "plot_current.hpp"
#include "../session/world_bridge.hpp"
#include <pybind11/pybind11.h>
#include <cstdlib>
#include <memory>
#include <thread>

namespace py=pybind11;
namespace {
void owner_thread(std::thread::id owner) {
    if(std::this_thread::get_id()!=owner)throw std::runtime_error("Sign binding off Python owner");
}
void checked(int ok,char* error) {
    std::unique_ptr<char,decltype(&std::free)> cleanup(error,std::free);
    if(!ok)throw std::runtime_error(error?error:"Sign operation failed");
}


py::bytes narrow_caption(py::handle value,py::handle unicodeType) {
    if(value.is_none())return py::bytes("",0);
    if(PyObject_TypeCheck(value.ptr(),reinterpret_cast<PyTypeObject*>(unicodeType.ptr())))
        throw py::type_error("Sign caption requires a Python 2 byte string");
    if(PyBytes_Check(value.ptr()))return py::reinterpret_borrow<py::bytes>(value);
    if(PyUnicode_Check(value.ptr())) {
        auto encoded=PyUnicode_AsLatin1String(value.ptr());
        if(!encoded)throw py::error_already_set();
        return py::reinterpret_steal<py::bytes>(encoded);
    }
    throw py::type_error("Sign caption requires a Python 2 byte string");
}
}
void x5_bind_signs(PyObject* extensions,PyObject* bootstrap,uintptr_t token,void* module,void* base) {
    const auto thread=std::this_thread::get_id();
    auto boot=py::reinterpret_borrow<py::module_>(bootstrap);
    py::object unicodeType=boot.attr("_Unicode");
    auto send=py::cpp_function([token,thread,module,base,unicodeType](int op,py::object object,int32_t player,py::object caption) {
        owner_thread(thread);
        auto bytes=narrow_caption(caption,unicodeType);
        CvPlot* plot=nullptr;
        if(!x5_read_current_plot(object.ptr(),module,base,plot))throw py::type_error("Sign requires CyPlot");
        int x,y;
        {
            x5abi::SDKScope sdk;
            const auto coordinates=x5world::Session(module,base).plots();
            x=coordinates.x(plot);y=coordinates.y(plot);
        }
        char* text=nullptr;Py_ssize_t length{};
        if(PyBytes_AsStringAndSize(bytes.ptr(),&text,&length)<0)throw py::error_already_set();
        char* error=nullptr;int ok;
        {x5abi::HostCallback host;ok=x5_script_sign_send(token,op,x,y,player,text,length,&error);}
        checked(ok,error);
    });
    auto count=py::cpp_function([token,thread] {
        owner_thread(thread);int32_t value{};char* error=nullptr;int ok;
        {x5abi::HostCallback host;ok=x5_script_sign_count(token,&value,&error);}
        checked(ok,error);return value;
    });
    auto at=py::cpp_function([token,thread](int32_t index) {
        owner_thread(thread);x5_script_sign_ref value{};char* error=nullptr;int ok;
        {x5abi::HostCallback host;ok=x5_script_sign_at(token,index,&value,&error);}
        checked(ok,error);return py::make_tuple(value.session,value.generation,value.serial);
    });
    auto read=py::cpp_function([token,thread](py::tuple key) {
        owner_thread(thread);
        if(key.size()!=3)throw py::value_error("invalid borrowed Sign identity");
        x5_script_sign_ref ref{key[0].cast<uintptr_t>(),key[1].cast<uint64_t>(),key[2].cast<uint64_t>()};
        x5_script_sign_value value{};char* error=nullptr;int ok;
        {x5abi::HostCallback host;ok=x5_script_sign_read(token,ref,&value,&error);}
        std::unique_ptr<uint16_t,decltype(&std::free)> caption(value.caption,std::free);
        checked(ok,error);

        auto bytes=value.units?py::bytes(reinterpret_cast<char*>(value.caption),value.units*2):py::bytes("",0);
        return py::make_tuple(value.x,value.y,value.player,std::move(bytes));
    });
    boot.attr("bind_signs")(py::reinterpret_borrow<py::module_>(extensions),std::move(send),std::move(count),std::move(at),std::move(read));
}
