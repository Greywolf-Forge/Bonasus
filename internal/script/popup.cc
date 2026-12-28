//go:build bts319 && linux && amd64 && cgo

#include "../gamecore/environment.hpp"
#include "../session/info_bridge.hpp"
#include "CvPopupInfo.h"
#include "CvDLLUtilityIFaceBase.h"
#include "CvDLLInterfaceIFaceBase.h"
#include <pybind11/pybind11.h>
#include <thread>

namespace py=pybind11;
namespace {
struct PopupAPI {
    void *mod,*base;
    const std::thread::id owner=std::this_thread::get_id();
    template<class T>T get(const char *name)const{return x5info::symbol<T>(mod,base,name);}
    using Destruct=void(*)(CvPopupInfo*);
    using Scoped=std::unique_ptr<CvPopupInfo,Destruct>;
    Scoped make()const {
        auto constructor=get<void(*)(CvPopupInfo*,ButtonPopupTypes,int,int,int,int,bool,bool)>("_ZN11CvPopupInfoC1E16ButtonPopupTypesiiiibb");
        auto destroy=get<Destruct>("_ZN11CvPopupInfoD0Ev");
        auto *p=static_cast<CvPopupInfo*>(::operator new(sizeof(CvPopupInfo)));
        try{constructor(p,BUTTONPOPUP_TEXT,-1,-1,-1,0,false,false);}
        catch(...){::operator delete(p);throw;}
        return Scoped(p,destroy);
    }
    void enqueue(py::dict fields,py::list buttons,int player)const {
        if(std::this_thread::get_id()!=owner)throw std::runtime_error("popup submission requires the SDK owner");
        x5abi::SDKScope scope;
        auto src=make();
        if(fields.contains("kind")){
            const int kind=fields["kind"].cast<int>();
            if(kind<0||kind>=NUM_BUTTONPOPUP_TYPES)throw py::value_error("invalid SDK popup type");
            get<void(*)(CvPopupInfo*,ButtonPopupTypes)>("_ZN11CvPopupInfo18setButtonPopupTypeE16ButtonPopupTypes")(src.get(),static_cast<ButtonPopupTypes>(kind));
        }
        for(auto [field,symbol]:{std::pair{"d1","_ZN11CvPopupInfo8setData1Ei"},{"d2","_ZN11CvPopupInfo8setData2Ei"},{"d3","_ZN11CvPopupInfo8setData3Ei"},{"flags","_ZN11CvPopupInfo8setFlagsEi"}})
            if(fields.contains(field))get<void(*)(CvPopupInfo*,int)>(symbol)(src.get(),fields[field].cast<int>());
        for(auto [field,symbol]:{std::pair{"o1","_ZN11CvPopupInfo10setOption1Eb"},{"o2","_ZN11CvPopupInfo10setOption2Eb"}})
            if(fields.contains(field))get<void(*)(CvPopupInfo*,bool)>(symbol)(src.get(),fields[field].cast<bool>());
        if(fields.contains("text"))get<void(*)(CvPopupInfo*,const wchar_t*)>("_ZN11CvPopupInfo7setTextEPKw")(src.get(),fields["text"].cast<std::wstring>().c_str());
        for(auto [field,symbol]:{std::pair{"focus","_ZN11CvPopupInfo24setOnFocusPythonCallbackEPKc"},{"click","_ZN11CvPopupInfo26setOnClickedPythonCallbackEPKc"},{"module","_ZN11CvPopupInfo15setPythonModuleEPKc"}})
            if(fields.contains(field))get<void(*)(CvPopupInfo*,const char*)>(symbol)(src.get(),fields[field].cast<std::string>().c_str());
        for(auto button:buttons){
            const auto b=py::cast<py::tuple>(button);
            get<void(*)(CvPopupInfo*,const wchar_t*,const char*)>("_ZN11CvPopupInfo15addPythonButtonEPKwPKc")(src.get(),b[0].cast<std::wstring>().c_str(),b[1].cast<std::string>().c_str());
        }
        auto copy=make();
        get<const CvPopupInfo&(*)(CvPopupInfo*,const CvPopupInfo&)>("_ZN11CvPopupInfoaSERKS_")(copy.get(),*src);
        auto *gc=get<CvGlobals*>("gGlobals");
        auto *dll=get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(gc);
        if(!dll)throw std::runtime_error("popup submission outside bound application");
        dll->getInterfaceIFace()->addPopup(copy.release(),static_cast<PlayerTypes>(player),false,false);
    }
};
}
void x5_bind_popup(PyObject *module,PyObject *loader,void *mod,void *base){
    PopupAPI api{mod,base};
    auto submit=py::cpp_function([api](py::dict fields,py::list buttons,int id){api.enqueue(fields,buttons,id);});
    py::reinterpret_borrow<py::module_>(loader).attr("bind_popup")(py::reinterpret_borrow<py::module_>(module),std::move(submit));
}
