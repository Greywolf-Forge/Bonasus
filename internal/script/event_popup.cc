//go:build bts319 && linux && amd64 && cgo

#include "event_popup.h"
#include "../gamecore/environment.hpp"
#include "CvGameCoreDLL.h"
#include "CvPopupReturn.h"
#include <pybind11/pybind11.h>
#include <cstdio>
#include <cstdlib>
#include <memory>
#include <thread>

namespace py=pybind11;
namespace {


struct Return {
    const PopupReturn *value=nullptr;
    bool expired=false;
    const PopupReturn *read() const {
        if(expired)throw std::runtime_error("popup response has left its event callback");
        return value;
    }
};
}
void x5_bind_event_popups(PyObject *module,PyObject *loader,uintptr_t token) {
    auto ext=py::reinterpret_borrow<py::module_>(module);
    if(py::hasattr(ext,"CyPopupReturn"))throw std::runtime_error("SDK already provides CyPopupReturn");
    py::class_<Return>(ext,"CyPopupReturn")
        .def(py::init<>())
        .def("isNone",[](const Return &r){return r.read()==nullptr;})
        .def("getButtonClicked",[](const Return &r){auto *v=r.read();return v?v->getButtonClicked():-1;})
        .def("getEditBoxString",[](const Return &r,int group){
            auto *v=r.read();auto *text=v?v->getEditBoxString(group):nullptr;
            return std::wstring(text?text:L"");
        })
        .def("getSelectedListBoxValue",[](const Return &r,int group){
            auto *v=r.read();return v?v->getSelectedListBoxValue(group):-1;
        })
        .def("getSpinnerWidgetValue",[](const Return &r,int group){
            auto *v=r.read();return v?v->getCurrentSpinBoxValue(group):-1;
        })
        .def("getSelectedRadioButton",[](const Return &r,int group){
            auto *v=r.read();if(!v)return -1;
            if(group<0||group>=v->getRadioButtonSize())throw py::index_error("missing popup radio group");
            return v->getSelectedRadioButton(group);
        })
        .def("getSelectedPullDownValue",[](const Return &r,int group){
            auto *v=r.read();if(!v)return -1;
            if(group<0||group>=v->getPulldownSize())throw py::index_error("missing popup pulldown group");
            return v->getSelectedPullDownValue(group);
        });
    auto owner=std::this_thread::get_id();
    auto begin=py::cpp_function([token,owner](){
        if(std::this_thread::get_id()!=owner)throw std::runtime_error("popup created off Python owner");
        int success;char *error=nullptr;
        {x5abi::HostCallback host;success=x5_begin_python_form(token,&error);}
        std::unique_ptr<char,decltype(&std::free)> detail(error,std::free);
        if(!success)throw std::runtime_error(error?error:"could not create Python popup");
    });
    auto submit=py::cpp_function([token,owner](std::string form,bool ok,py::function reply){
        if(std::this_thread::get_id()!=owner)throw std::runtime_error("popup submitted off Python owner");
        int success;char *error=nullptr;
        {x5abi::HostCallback host;success=x5_open_python_form(token,form.data(),ok,reply.ptr(),&error);}
        std::unique_ptr<char,decltype(&std::free)> detail(error,std::free);
        if(!success)throw std::runtime_error(error?error:"could not open Python popup");

        reply.release();
    });
    py::reinterpret_borrow<py::module_>(loader).attr("bind_event_popups")(ext,std::move(begin),std::move(submit));
}

extern "C" int x5_reply_python_form(void *receiver,int32_t button,const x5_edit_value *edits,
                                     size_t count,const x5_spin_value *spins,size_t spinCount,const x5_pull_value *pulls,size_t pullCount,
                                     const x5_pull_value *radios,size_t radioCount,const x5_pull_value *checks,size_t checkCount,const x5_pull_value *lists,size_t listCount,x5_python_failure *f) {
    try {
        x5abi::SDKScope scope;
        if(!PyGILState_Check())throw std::runtime_error("popup reply off Python owner");
        PopupReturn result;
        result.setButtonClicked(button);
        for(size_t i=0;i<count;i++){
            if(edits[i].group<0)throw std::runtime_error("negative edit group");
            auto value=py::str(edits[i].text).cast<std::wstring>();
            result.setEditBoxString(CvWString(value.c_str()),edits[i].group);
        }
        for(size_t i=0;i<spinCount;i++){
            if(spins[i].group<0)throw std::runtime_error("negative SpinBox index");

            result.setCurrentSpinBoxValue(spins[i].value,spins[i].group);
        }
        for(size_t i=0;i<pullCount;i++){
            if(pulls[i].group<0)throw std::runtime_error("negative PullDown group");
            result.setSelectedPulldownValue(pulls[i].value,pulls[i].group);
        }
        for(size_t i=0;i<checkCount;i++) result.setCheckboxBitfield(checks[i].value,checks[i].group);
        for(size_t i=0;i<radioCount;i++) result.setSelectedRadioButton(radios[i].value,radios[i].group);
        for(size_t i=0;i<listCount;i++) result.setSelectedListBoxValue(lists[i].value,lists[i].group);
        auto response=py::cast(Return{&result,false});
        auto &handle=response.cast<Return&>();
        try{py::reinterpret_borrow<py::function>(static_cast<PyObject*>(receiver))(response);}
        catch(...){handle.value=nullptr;handle.expired=true;throw;}
        handle.value=nullptr;handle.expired=true;
        return 1;
    }catch(const std::exception& e){std::snprintf(f->message,sizeof(f->message),"%s",e.what());}
    catch(...){std::snprintf(f->message,sizeof(f->message),"unknown Python popup error");}
    return 0;
}
extern "C" void x5_release_python_form(void *receiver) {
    x5abi::SDKScope scope;
    Py_DECREF(static_cast<PyObject*>(receiver));
}
