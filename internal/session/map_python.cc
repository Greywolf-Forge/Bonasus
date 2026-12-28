//go:build bts319 && linux && amd64 && cgo

#include "map_python.h"
#include "terrain.h"
#include "../gamecore/environment.hpp"
#include "CvGameCoreDLL.h"
#include "CvDLLPythonIFaceBase.h"
#include "CvInitCore.h"
#include <cstdlib>
#include <cstring>
#include "../gamecore/sdk_symbol.hpp"
#include <memory>
#include <stdexcept>

namespace {
#ifdef X5_AND1091
using PythonLong = long;
#else
using PythonLong = std::int32_t;
#endif
using Ref=std::unique_ptr<PyObject,decltype(&Py_DecRef)>;
class Python final : public CvDLLPythonIFaceBase {
    uintptr_t owner_;
    void *provider_,*base_;
    std::string module_;
    bool refuse(const char *reason) {
        x5abi::HostCallback host;
        x5_python_refused(owner_,const_cast<char*>(reason));
        return false;
    }
    bool other(const char *name,void *arguments,const char *type){
        Ref cleanup(static_cast<PyObject*>(arguments),Py_DecRef);
        return name ? refuse(type) : false;
    }


    template<class Out,class Convert>
    bool valueList(const char *name,const char *method,void *arguments,int kind,Out *out,Convert convert){
        Ref cleanup(static_cast<PyObject*>(arguments),Py_DecRef);
        if(!name)return false;
        if(!out||!method||!isInitialized())return refuse("invalid Python result callback");
        int32_t *data{};size_t count{};int status;
        {x5abi::HostCallback host;
         status=x5_map_other(owner_,const_cast<char*>(name),const_cast<char*>(method),arguments,kind,&data,&count);}
        std::unique_ptr<int32_t,decltype(&std::free)> owned(data,std::free);
        if(status==X5_PY_WRITE_RESULT){
            out->clear();
            for(size_t i=0;i<count;++i)out->push_back(convert(data[i]));
        }
        return status!=0;
    }
public:
    Python(uintptr_t owner,void* provider,void *base):owner_(owner),provider_(provider),base_(base){}
    bool isInitialized() override {
        x5abi::HostCallback host;
        return x5_map_live(owner_)!=0 && Py_IsInitialized();
    }
    const char *getMapScriptModule() override {
        try {
            const auto current=x5_sdk_map_name(provider_,base_);
            x5abi::HostCallback host;
            std::unique_ptr<char,decltype(&std::free)> name(
                x5_selected_map(owner_,reinterpret_cast<x5_wide*>(const_cast<wchar_t*>(current.data())),current.size()),std::free);
            if(!name)return nullptr;
            if(module_!=name.get())module_=name.get();
            return module_.c_str();
        } catch(const std::exception &e){refuse(e.what());return nullptr;}
    }
    PyObject *MakeFunctionArgs(void **items,int n) override {


        if (!Py_IsInitialized() || !PyGILState_Check() || n<0 || (n && !items)) {refuse("invalid MakeFunctionArgs owner or array");return nullptr;}
        Ref tuple(PyTuple_New(n),Py_DecRef);
        if (!tuple) {
            for(int i=0;i<n;i++) Py_XDECREF(static_cast<PyObject*>(items[i]));
            PyErr_Clear();refuse("cannot allocate SDK Python tuple");return nullptr;
        }
        for(int i=0;i<n;i++){
            auto *item=static_cast<PyObject*>(items[i]);
            if (!item) {
                for(int j=i+1;j<n;j++) Py_XDECREF(static_cast<PyObject*>(items[j]));
                refuse("null SDK Python argument");return nullptr;
            }
            PyTuple_SET_ITEM(tuple.get(),i,item);
        }
        auto *args=PyTuple_Pack(1,tuple.get());
        if(!args){PyErr_Clear();refuse("cannot allocate SDK argument envelope");}
        return args;
    }
    bool callFunction(const char *name,const char *method,void *args,PythonLong *out) override {
        Ref cleanup(static_cast<PyObject*>(args),Py_DecRef);
        if(!name)return false;
        if (!method || !out || !isInitialized()) return refuse("invalid SDK scalar callback");
        x5abi::HostCallback host;
        std::int32_t result{};
        if (!x5_map_scalar(owner_,const_cast<char*>(name),const_cast<char*>(method),args,&result)) return false;
        *out=result;
        return true;
    }
    bool moduleExists(const char *name,bool load)override{
        x5abi::HostCallback host;
        return x5_module_exists(owner_,const_cast<char*>(name),load)!=0;
    }
    bool callFunction(const char *name,const char *method,void *a)override{
        Ref cleanup(static_cast<PyObject*>(a),Py_DecRef);
        if(!name)return false;
        if(!method || !isInitialized())return refuse("invalid Python void callback");
        x5abi::HostCallback host;
        return x5_map_other(owner_,const_cast<char*>(name),const_cast<char*>(method),a,X5_RESULT_VOID,nullptr,nullptr)!=0;
    }
    bool callFunction(const char *name,const char *method,void *a,CvString *out)override{
        return valueList(name,method,a,X5_RESULT_NARROW,out,[](int32_t v){return static_cast<char>(v);});
    }
    bool callFunction(const char *name,const char *method,void *a,CvWString *out)override{
        Ref cleanup(static_cast<PyObject*>(a),Py_DecRef);
        if(!name)return false;
        if(!out||!method||!isInitialized())return refuse("invalid SDK wide callback");
        int32_t *ptr{};size_t count{};int status;
        {x5abi::HostCallback host;
         status=x5_map_other(owner_,const_cast<char*>(name),const_cast<char*>(method),a,X5_RESULT_WIDE,&ptr,&count);}
        std::unique_ptr<int32_t,decltype(&std::free)> owned(ptr,std::free);
        if(status==X5_PY_WRITE_RESULT){if(count)out->assign(ptr,ptr+count);else out->clear();}
        return status!=0;
    }
    bool callFunction(const char *name,const char *method,void *a,std::vector<byte>*out)override{
        return valueList(name,method,a,X5_RESULT_BYTES,out,[](int32_t v){return static_cast<byte>(v);});
    }
    bool callFunction(const char *name,const char *method,void *a,std::vector<int>*out)override{
        return valueList(name,method,a,X5_RESULT_VECTOR,out,[](int32_t v){return v;});
    }
    bool callFunction(const char *name,const char*,void *a,int*,int*)override{return other(name,a,"Python integer array result");}
    bool callFunction(const char *name,const char *method,void *a,std::vector<float>*out)override{
        return valueList(name,method,a,X5_RESULT_FLOATS,out,[](int32_t v){float number;std::memcpy(&number,&v,sizeof(number));return number;});
    }
    bool callPythonFunction(const char*,const char*,int,PythonLong*)override{return refuse("single argument Python helper");}
    bool pythonUsingDefaultImpl()override{x5abi::HostCallback host;return x5_map_default(owner_)!=0;}
};
template<class T>T sdk(void*module,void*base,const char*name){
    return x5abi::sdk_symbol<T>(module, base, name);
}
}
CvDLLPythonIFaceBase *x5_python_interface_new(uintptr_t owner,void *provider,void *base){return new Python(owner,provider,base);}
void x5_python_interface_free(CvDLLPythonIFaceBase *object){delete static_cast<Python*>(object);}

extern "C" int x5_select_map_v1(void *module,void *base,const x5_wide *key,size_t size,x5_map_settings *out,x5_failure *err){
    try {
        x5abi::SDKScope fp;
        auto*gc=sdk<CvGlobals*>(module,base,"gGlobals");
        auto&init=sdk<CvInitCore&(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals11getInitCoreEv")(gc);
        auto set=sdk<void(*)(CvInitCore*,const CvWString&)>(module,base,"_ZN10CvInitCore16setMapScriptNameERK9CvWString");
        auto get=sdk<CvWString(*)(const CvInitCore*)>(module,base,"_ZNK10CvInitCore16getMapScriptNameEv");
        auto option=sdk<int(*)(const CvInitCore*,int)>(module,base,"_ZNK10CvInitCore18getCustomMapOptionEi");
        CvWString name;name.assign(reinterpret_cast<const wchar_t*>(key),size);
        set(&init,name);
        if(get(&init)!=name)throw std::runtime_error("SDK map name readback differs");
        out->count=init.getNumCustomMapOptions();out->hidden=init.getNumHiddenCustomMapOptions();
        if(out->count<0)throw std::runtime_error("negative SDK option count");
        if(out->count) {
            out->values=static_cast<int32_t*>(std::malloc(size_t(out->count)*sizeof(int32_t)));
            if(!out->values)throw std::bad_alloc{};
            for(int i=0;i<out->count;i++)out->values[i]=option(&init,i);
        }
        return 1;
    }catch(const std::exception&e){std::snprintf(err->text,sizeof(err->text),"%s",e.what());}
    catch(...){std::snprintf(err->text,sizeof(err->text),"unexpected map selection failure");}
    return 0;
}
