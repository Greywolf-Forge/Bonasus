//go:build bts319 && linux && amd64 && cgo

#include "xml.h"
#include "xml_callbacks.h"
#include "xml_context.hpp"
#include <climits>
#include <codecvt>
#include <locale>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include "../gamecore/sdk_symbol.hpp"
#include <memory>
#include <stdexcept>
#include <type_traits>
#include "CvGameCoreDLL.h"
#include "CvDLLXMLIFaceBase.h"
#include "CvXMLLoadUtility.h"
#include "FVariableSystem.h"

namespace {
using x5xml::Contract;
using x5xml::ReadScope;
void reject(const char *reason) {ReadScope::reject(reason);}

class XML final : public CvDLLXmlIFaceBase {
    uintptr_t owner;
    struct Cursor {
        XML *parent;
        uintptr_t handle;
        size_t field_capacity{};
    };
    struct Schema { XML *parent; };
    Cursor *cursor(FXml *xml) {
        auto *p=reinterpret_cast<Cursor*>(xml);
        if (!p || p->parent!=this) {reject("foreign SDK XML cursor"); return nullptr;}
        return p;
    }
    FXml *create(FXmlSchemaCache *cache) {
        if (cache && reinterpret_cast<Schema*>(cache)->parent!=this) {
            reject("foreign SDK schema cache"); return nullptr;
        }
        auto p=std::make_unique<Cursor>();
        x5abi::HostCallback host;
        p->parent=this; p->handle=x5_xml_create(owner);
        if (!p->handle) {reject("Go failed to create XML cursor");return nullptr;}
        return reinterpret_cast<FXml*>(p.release());
    }
    void destroy(FXml *&xml) {
        if (!xml) return;
        auto *p=cursor(xml);
        if (!p) return;
        x5abi::HostCallback host;
        x5_xml_destroy(p->handle); delete p; xml=nullptr;
    }
    void release_schema(FXmlSchemaCache *&cache) {
        if (!cache) return;
        auto *p=reinterpret_cast<Schema*>(cache);
        if (p->parent!=this) {reject("foreign SDK schema cache");return;}
        delete p; cache=nullptr;
    }
    int op(FXml *xml,int operation,const char *arg=nullptr) {
        auto *p=cursor(xml); if (!p) return 0;
        x5abi::HostCallback host;
        int result=x5_xml_op(p->handle,operation,const_cast<char*>(arg));
        if (operation==X5_LOAD) p->field_capacity=0;
        if (operation==X5_LOCATE && ReadScope::allows(Contract::PreMenu)) {




            p->field_capacity=result>0
                ? (std::strcmp(arg,"Civ4AnimationPathInfos/AnimationPaths/AnimationPath")==0 ? 1024 : 256) : 0;
        }
        if (operation==X5_LOCATE && ReadScope::allows(Contract::PostMenu)) {


            bool model=std::strcmp(arg,"Civ4RouteModelInfos/RouteModelInfos/RouteModelInfo")==0 ||
                       std::strcmp(arg,"Civ4RiverModelInfos/RiverModelInfos/RiverModelInfo")==0;
            p->field_capacity=result>0?(model?32:256):0;
        }
        if (result<0) {reject("Go XML cursor operation failed");return 0;}
        return result;
    }
    bool narrow(FXml *xml,int kind,char *out,size_t tag_capacity=0) {
        auto *p=cursor(xml); if (!p || !out) return false;
        size_t capacity=0;
        if (ReadScope::allows(Contract::GlobalDefines) && (kind==X5_TEXT || kind==X5_DATATYPE)) capacity=256;
        if (ReadScope::allows(Contract::GlobalTypes) && kind==X5_TEXT) capacity=256;
        if (ReadScope::allows(Contract::GlobalText) && kind==X5_TAG) capacity=tag_capacity;
        if (ReadScope::allows(Contract::PreMenu)) {
            if (kind==X5_NODE_TEXT && p->field_capacity==1024) capacity=1024;
            if (kind==X5_TEXT) capacity=p->field_capacity;
        }
        if (ReadScope::allows(Contract::PostMenu) && kind==X5_TEXT) capacity=p->field_capacity;
        if (!capacity) {reject("unqualified SDK XML output field");return false;}
        out[0]='\0';
        x5abi::HostCallback host;
        std::unique_ptr<char,decltype(&std::free)> data(x5_xml_string(p->handle,kind==X5_NODE_TEXT?X5_TEXT:kind),std::free);
        if (!data) {reject("Go XML string read failed");return false;}
        size_t len=std::strlen(data.get());
        if (len>=capacity) {reject("value exceeds verified SDK XML destination");return false;}
        std::memcpy(out,data.get(),len+1);
        return true;
    }
    bool text(FXml *xml,std::string &out) {
        auto *p=cursor(xml); if (!p) return false;
        x5abi::HostCallback host;
        std::unique_ptr<char,decltype(&std::free)> data(x5_xml_string(p->handle,X5_TEXT),std::free);
        if (!data) {reject("Go XML string read failed");return false;}
        out.assign(data.get());
        return true;
    }
    bool text(FXml *xml,std::wstring &out) {


        auto *p=cursor(xml); if (!p) return false;
        x5abi::HostCallback host;
        std::unique_ptr<char,decltype(&std::free)> data(x5_xml_string(p->handle,X5_RAW_TEXT),std::free);
        if (!data) {reject("Go XML wide string read failed");return false;}
        try {
            using Encoding=std::conditional_t<sizeof(wchar_t)==2,
                std::codecvt_utf8_utf16<wchar_t>,std::codecvt_utf8<wchar_t>>;
            std::wstring_convert<Encoding> convert;
            out=convert.from_bytes(data.get());
            return true;
        } catch (const std::range_error &) {reject("invalid XML Unicode text");return false;}
    }
    template<class T> bool number(FXml *xml,int kind,T *out) {
        if (!out) {reject("missing SDK XML numeric output");return false;}
        *out=T{};
        auto *p=cursor(xml); if (!p) return false;
        int64_t integer{};double floating{};
        x5abi::HostCallback host;
        if (x5_xml_number(p->handle,kind,&integer,&floating)!=1) {
            reject("invalid Go XML scalar");return false;
        }
        if constexpr (std::is_same_v<T,float>) *out=static_cast<T>(floating);
        else *out=static_cast<T>(integer);
        return true;
    }
public:
    explicit XML(uintptr_t value):owner(value){}
#include "x5_xml.inc"
};

template<class T> T bind(void *mod,void *base,const char *name) {
    return x5abi::sdk_symbol<T>(mod, base, name);
}
}
CvDLLXmlIFaceBase *x5_xml_interface_create(uintptr_t owner) {return new XML(owner);}
void x5_xml_interface_destroy(CvDLLXmlIFaceBase *iface) {delete static_cast<XML*>(iface);}

extern "C" int x5_load_defines_v1(void *mod,void *base,char *filename,x5_failure *err) {
    try {

        if (filename && std::snprintf(nullptr,0,"LoadCivXml (%s)",filename)>=256)
            throw std::runtime_error("ReadGlobalDefines filename exceeds original SDK log field");
        using Loader=CvXMLLoadUtility;
        auto *gc=bind<CvGlobals*>(mod,base,"gGlobals");
        auto variables=bind<FVariableSystem*(*)(CvGlobals*)>(mod,base,"_ZN9CvGlobals19getDefinesVarSystemEv");
        auto ctor=bind<void(*)(Loader*)>(mod,base,"_ZN16CvXMLLoadUtilityC1Ev");
        auto dtor=bind<void(*)(Loader*)>(mod,base,"_ZN16CvXMLLoadUtilityD1Ev");
        auto read=bind<bool(*)(Loader*,const char*,CvCacheObject*)>(mod,base,"_ZN16CvXMLLoadUtility17ReadGlobalDefinesEPKcP13CvCacheObject");
        auto full=bind<bool(*)(Loader*)>(mod,base,"_ZN16CvXMLLoadUtility16SetGlobalDefinesEv");
        ReadScope context(Contract::GlobalDefines);
        auto *vars=variables(gc);
        if (!vars) throw std::runtime_error("SDK defines require an initialized GameCore");
        alignas(Loader) unsigned char storage[sizeof(Loader)];
        auto *loader=reinterpret_cast<Loader*>(storage);
        ctor(loader);
        std::unique_ptr<Loader,decltype(dtor)> lifetime(loader,dtor);
        if (filename) {
            if (!read(loader,filename,nullptr)) throw std::runtime_error("SDK failed ReadGlobalDefines");
        } else if (!full(loader)) throw std::runtime_error("SDK failed SetGlobalDefines");
        lifetime.reset();
        context.check();
        return 1;
    } catch (const std::exception &e) {std::snprintf(err->text,sizeof(err->text),"%s",e.what());}
      catch (...) {std::snprintf(err->text,sizeof(err->text),"unknown SDK XML failure");}
    return 0;
}

extern "C" int x5_get_define_int_v1(void *mod,void *base,char *key,int32_t *value,x5_failure *err) {
    try {
        x5abi::SDKScope sdk;
        if (!key || !value) throw std::runtime_error("missing SDK define lookup argument");
        auto *gc=bind<CvGlobals*>(mod,base,"gGlobals");
        auto get=bind<int(*)(const CvGlobals*,const char*)>(mod,base,"_ZNK9CvGlobals12getDefineINTEPKc");
        *value=get(gc,key);
        return 1;
    } catch (const std::exception &e) {std::snprintf(err->text,sizeof(err->text),"%s",e.what());}
      catch (...) {std::snprintf(err->text,sizeof(err->text),"unknown SDK define lookup failure");}
    return 0;
}

#ifdef X5_AND1091


extern "C" int x5_define_kind_v1(void *module,void *base,char *key,x5_failure *err) {
    try {
        x5abi::SDKScope sdk;
        auto *gc=bind<cvInternalGlobals*>(module,base,"gGlobals");
        auto get=bind<FVariableSystem*(*)(cvInternalGlobals*)>(module,base,"_ZN9CvGlobals19getDefinesVarSystemEv");
        auto *variables=get(gc);
        if (!variables) throw std::runtime_error("SDK has no variable table");
        auto *v=variables->GetVariable(key);
        if (!v) return 0;
        switch (v->m_eType) {
            case FVARTYPE_INT: return 1;
            case FVARTYPE_STRING: return 2;
            case FVARTYPE_FLOAT: return 4;
            default: return 3;
        }
    } catch (const std::exception &e) {std::snprintf(err->text,sizeof(err->text),"%s",e.what());}
    catch (...) {std::snprintf(err->text,sizeof(err->text),"SDK variable type lookup failed");}
    return -1;
}
#endif
