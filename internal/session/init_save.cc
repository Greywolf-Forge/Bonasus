//go:build bts319 && linux && amd64 && cgo

#include "init_save.h"
#include "save_input.hpp"
#include "save_output.hpp"
#include "../gamecore/environment.hpp"
#include "CvGameCoreDLL.h"
#include "CvInitCore.h"
class CvGame;
#include "FDataStreamBase.h"
#include "../gamecore/stream.hpp"
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <cwchar>
#include "../gamecore/sdk_symbol.hpp"
#include <limits>
#include <memory>
#include <stdexcept>

namespace {
template<class T> T symbol(void *module, void *base,const char *name) {
    return x5abi::sdk_symbol<T>(module, base, name);
}
using x5save::Input;
using x5save::Output;

}

extern "C" int x5_read_saved_init_v1(void *module,void *base,uintptr_t owner,x5_init_summary *out,x5_failure *diag) {
    try {
        x5abi::SDKScope sdk;
        auto *gc=symbol<CvGlobals*>(module,base,"gGlobals");
        auto loaded=symbol<CvInitCore&(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals17getLoadedInitCoreEv");
        auto read=symbol<void(*)(CvInitCore*,FDataStreamBase*)>(module,base,"_ZN10CvInitCore4readEP15FDataStreamBase");
        auto password=symbol<const CvWString&(*)(const CvInitCore*,PlayerTypes)>(module,base,"_ZNK10CvInitCore14getCivPasswordE11PlayerTypes");
        auto players=symbol<int(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals14getMAX_PLAYERSEv");
        Input input(owner);
        auto& core=loaded(gc);
        read(&core,&input);
        out->players=players(gc);
        if (out->players < 0) throw std::runtime_error("negative player count in SDK InitCore");
        const auto map=symbol<CvWString(*)(const CvInitCore*)>(module,base,"_ZNK10CvInitCore16getMapScriptNameEv")(&core);
        {
            x5abi::HostCallback host;
            auto *chars=reinterpret_cast<x5_wide*>(const_cast<wchar_t*>(map.data()));
            if (!x5_save_map_name(owner,chars,map.size())) throw std::runtime_error("SDK map name copy failed");
        }
        input.contribute(core.getAdminPassword());
        input.contribute(core.getGamePassword());
        for (int i=0;i<out->players;++i) input.contribute(password(&core,static_cast<PlayerTypes>(i)));
        out->turn=core.getGameTurn();
        out->victories=core.getNumVictories();
        out->custom_options=core.getNumCustomMapOptions();
        return 1;
    } catch (const std::exception& e) { std::snprintf(diag->text,sizeof(diag->text),"%s",e.what()); }
      catch (...) {std::snprintf(diag->text,sizeof(diag->text),"unknown SDK InitCore read error");}
    return 0;
}

extern "C" int x5_write_active_init_v1(void *module,void *base,uintptr_t owner,x5_failure *diag) {
    try {
        x5abi::SDKScope sdk;
        auto *gc=symbol<CvGlobals*>(module,base,"gGlobals");
        auto game=symbol<CvGame*(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals14getGamePointerEv");
        if (!game(gc)) throw std::runtime_error("InitCore write requires initialized SDK globals");
        auto active=symbol<CvInitCore&(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals11getInitCoreEv");
        auto write=symbol<void(*)(CvInitCore*,FDataStreamBase*)>(module,base,"_ZN10CvInitCore5writeEP15FDataStreamBase");
        Output stream(owner);
        write(&active(gc),&stream);
        return 1;
    } catch (const std::exception& e) {std::snprintf(diag->text,sizeof(diag->text),"%s",e.what());}
      catch (...) {std::snprintf(diag->text,sizeof(diag->text),"unknown SDK InitCore write error");}
    return 0;
}
