#pragma once
#include "basic.h"
#include "../gamecore/image.hpp"
#include "CvGameCoreDLL.h"
#include "FVariableSystem.h"
#include "CvDLLXMLIFaceBase.h"
#include "CvXMLLoadUtility.h"
#include <cwchar>
#include "../gamecore/sdk_symbol.hpp"
#include <limits>
#include <memory>
#include <stdexcept>
#include <type_traits>

namespace x5info {
template<class T> T symbol(void *module,void *base,const char *name) {
    return x5abi::sdk_symbol<T>(module, base, name);
}
using InfoList=std::vector<CvInfoBase*>&(*)(CvGlobals*);
using GetType=const char*(*)(const CvInfoBase*);
using TextKey=const wchar_t*(*)(const CvInfoBase*);
using Find=int(*)(const CvGlobals*,const char*,bool);
template<class Item>
x5_info_types snapshot(const std::vector<Item*> &items,CvGlobals *gc,GetType get,TextKey text,Find find,
                       bool(*get_default)(const Item*)=nullptr) {
    if (items.size()>std::numeric_limits<int32_t>::max()) throw std::runtime_error("SDK Info count exceeds int32");
    auto rows=std::make_unique<x5_basic_row[]>(items.size());
    for (size_t i=0;i<items.size();++i) {
        if (!items[i]) throw std::runtime_error("null SDK Info object");
        rows[i].type=get(items[i]);
        rows[i].default_value=get_default?int(get_default(items[i])):-1;
        auto *key=text(items[i]);
        rows[i].text=reinterpret_cast<const x5_wide*>(key);
        rows[i].text_count=key?std::wcslen(key):0;


        if (rows[i].type && find(gc,rows[i].type,true)!=static_cast<int>(i))
            throw std::runtime_error("SDK Info has inconsistent type index");
    }
    return {rows.release(),static_cast<int32_t>(items.size())};
}

template<class Result=bool>
inline void load_family(void *module,void *base,const char *entry) {
    using Loader=CvXMLLoadUtility;
    auto ctor=symbol<void(*)(Loader*)>(module,base,"_ZN16CvXMLLoadUtilityC1Ev");
    auto dtor=symbol<void(*)(Loader*)>(module,base,"_ZN16CvXMLLoadUtilityD1Ev");
    auto load=symbol<Result(*)(Loader*)>(module,base,entry);
    alignas(Loader) unsigned char storage[sizeof(Loader)];
    auto *loader=reinterpret_cast<Loader*>(storage);
    ctor(loader);
    std::unique_ptr<Loader,decltype(dtor)> lifetime(loader,dtor);
    if constexpr (std::is_void_v<Result>) load(loader);
    else if (!load(loader)) throw std::runtime_error(entry);
}

}
