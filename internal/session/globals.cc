//go:build bts319 && linux && amd64 && cgo

#include "bridge.h"
#include "audio.h"
#include "map_python.h"
#include "names.h"
extern "C" int x5_utility_mod_name(uintptr_t,int,char**);
extern "C" int x5_host_modem(uintptr_t,int,int);
extern "C" int x5_host_ini_set(uintptr_t,char*,char*,char*);
extern "C" void x5_host_update(uintptr_t);
extern "C" void x5_host_progress(uintptr_t,char*);
#include "../gamecore/environment.hpp"
#include "xml_callbacks.h"
#include "xml.h"
#include "text.h"
#include "font.h"
#ifndef X5_LEGACY_TEXT
#include "typed_text.hpp"
#endif
#if defined(X5_SDK_RANGE)
#include "range_platform.hpp"
#elif defined(X5_AND1091)
#include "and_platform.hpp"
#endif
#include "xml_context.hpp"
#include <cwchar>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include "../gamecore/sdk_symbol.hpp"
#include <limits>
#include <memory>
#include <vector>
#include <stdexcept>
#include "CvGameCoreDLL.h"
#ifdef X5_LEGACY_TEXT
#include "legacy_text.hpp"
#endif
#include "globals/menu_stages.inc"
#if defined(X5_AND1091) || defined(X5_RETAINED_XML_LOADER) || defined(X5_SHARED_GAMEFONT_SLOTS)
#include "info_bridge.hpp"
#endif
#include "feedback.hpp"
#include "players.h"
#include "crt_file.hpp"
#include "trigger.h"
#include "finders.h"
#include "terrain.h"
#include "plot_visuals.hpp"
#include "entities.h"
#include "persistence.h"
#include "transport.h"
#include "deal.h"
#include "player_packet.h"
#include "game_info.h"
#include "engine.h"
#include "replay.h"
#include "saved_player.h"
#include "diplomacy.h"
#include "saved_statistics.h"


namespace {
[[noreturn]] void terminal(const char *why) noexcept {

    std::fprintf(stderr, "X5 terminal SDK lifecycle error: %s\n", why);
    std::fflush(stderr);
    std::_Exit(70);
}

class Utility final : public CvDLLUtilityIFaceBase
#ifdef X5_SDK_RANGE
    , public x5platform::Files
#endif
{
public:
    explicit Utility(uintptr_t services,void *mod,void *base) : plotVisuals_(services,mod,base),services_(services),module_(mod),base_(base),feedback_(services,mod,base) {



#ifndef X5_AND1091
        bindEngine();
#endif
    }
    void bindEngine() {
        engine_.reset(x5_engine_new(services_,module_,base_));
    }
    ~Utility() { engine_.reset(); if (entities_) x5_entities_delete(entities_); if (finders_) x5_finders_delete(finders_); if (python_) x5_python_interface_free(python_); if (xml_) x5_xml_interface_destroy(xml_); }
    void globalsReady(){if(finders_)x5_finders_globals_ready(finders_);}
    void detachFinders(){if(finders_)x5_finders_detach(finders_);}
#ifdef X5_RETAINED_XML_LOADER
    void loadSessionMenu() {
        using Loader = CvXMLLoadUtility;
        if (loader_) throw std::runtime_error("SDK menu XML loader already bound");
        auto construct = x5info::symbol<void(*)(Loader*)>(module_,base_,"_ZN16CvXMLLoadUtilityC1Ev");
        auto load = x5info::symbol<bool(*)(Loader*)>(module_,base_,"_ZN16CvXMLLoadUtility18LoadPreMenuGlobalsEv");
        auto destroy = x5info::symbol<void(*)(Loader*)>(module_,base_,"_ZN16CvXMLLoadUtilityD1Ev");
        set_loader_ = x5info::symbol<decltype(set_loader_)>(module_,base_,"_ZN9CvGlobals17setXMLLoadUtilityEP16CvXMLLoadUtility");
        auto *p = reinterpret_cast<Loader*>(loader_storage_);
        construct(p);
        loader_ = {p,destroy};
        if (!load(p)) throw std::runtime_error("LoadPreMenuGlobals");
    }
    void releaseSessionMenu(CvGlobals *gc) {
        if (!loader_) return;
        set_loader_(gc,nullptr);
        loader_.reset();
    }
private:
    alignas(CvXMLLoadUtility) unsigned char loader_storage_[sizeof(CvXMLLoadUtility)];
    std::unique_ptr<CvXMLLoadUtility,void(*)(CvXMLLoadUtility*)> loader_{nullptr,nullptr};
    void (*set_loader_)(CvGlobals*,CvXMLLoadUtility*){};
public:
#endif
#if (defined(X5_AND1091) && !defined(X5_SDK_RANGE)) || defined(X5_SHARED_GAMEFONT_SLOTS)

    void cleanTGA(){x5info::load_family<void>(module_,base_,"_ZN16CvXMLLoadUtility8cleanTGAEv");}
#endif
private:
    x5plot::Visuals plotVisuals_;
    std::unique_ptr<CvDLLEngineIFaceBase,decltype(&x5_engine_delete)> engine_{nullptr,x5_engine_delete};
    CvDLLEngineIFaceBase *engine(){return engine_.get();}
    CvDLLEntityIFaceBase *entities_{};
    CvDLLEntityIFaceBase *entities(){if(!entities_)entities_=x5_entities_new(services_,module_,base_);return entities_;}
    CvDLLFAStarIFaceBase *finders_{};
    CvDLLFAStarIFaceBase *finders(){if(!finders_)finders_=x5_finders_new(services_);return finders_;}
    uintptr_t services_;
    void *module_,*base_;
    mutable std::string modNames_[2];
    mutable bool modNamesRead_[2]{};
    const char* modName(bool full) const {
        const auto index=full?1:0;
        if(!modNamesRead_[index]){
            char *text{};
            x5abi::HostCallback callback;
            if(!x5_utility_mod_name(services_,full,&text))
                throw std::runtime_error("application mod name unavailable");
            std::unique_ptr<char,decltype(&std::free)> owned(text,std::free);
            if(text)modNames_[index]=text;
            modNamesRead_[index]=true;
        }
        return modNames_[index].empty()?nullptr:modNames_[index].c_str();
    }
    CvWString mapName(){return x5_sdk_map_name(module_,base_);}
    x5iface::Feedback feedback_;
    CvDLLPythonIFaceBase *python_{};
    CvDLLPythonIFaceBase *pythonInterface() {
        if(!python_) python_=x5_python_interface_new(services_,module_,base_);
        return python_;
    }
    CvDLLXmlIFaceBase *xml_{};
    CvDLLXmlIFaceBase *xmlInterface() {
        if (!xml_) xml_ = x5_xml_interface_create(services_);
        return xml_;
    }
    void strip_name(CvWString &text) {
        size_t n=text.size();
        x5abi::HostCallback host;
        if (x5_strip_name(services_,reinterpret_cast<x5_wide*>(text.data()),&n))
            text.resize(n);
    }
    int audio_tag(const TCHAR *name, int category) const {
        static_assert(AUDIOTAG_NONE == -1 && AUDIOTAG_2DSCRIPT == 3 &&
                      AUDIOTAG_3DSCRIPT == 4 && AUDIOTAG_SOUNDSCAPE == 5);
        x5abi::HostCallback host;
        return x5_audio_tag(services_, const_cast<char*>(name), category);
    }
    bool audio_disabled() const {
        x5abi::HostCallback host;
        return x5_audio_disabled(services_);
    }
    CvWString objectText(const CvWString& key,uint32_t form,bool raw) {
        x5_wide *data{};size_t length{};
        {
            x5abi::HostCallback host;
            if (!x5_object_text(services_,reinterpret_cast<x5_wide*>(const_cast<wchar_t*>(key.c_str())),key.size(),form,raw,&data,&length))
                return {};
        }
        std::unique_ptr<x5_wide,decltype(&std::free)> owned(data,std::free);
        CvWString out;
        if (length) out.assign(reinterpret_cast<const wchar_t*>(data),length);
        return out;
    }
    unsigned forms(const CvWString& key) {
        x5abi::HostCallback host;
        uint32_t count{};
        x5_num_forms(services_,reinterpret_cast<x5_wide*>(const_cast<wchar_t*>(key.c_str())),key.size(),&count);
        return count;
    }
    int language() const {
        x5abi::HostCallback host;
        return x5_text_language(services_);
    }
    void add_text(const char *key, const wchar_t *v, const wchar_t *g, const wchar_t *p) {
        if (!v || !g || !p) {x5xml::ReadScope::reject("null GameCore localization strings"); return;}
        const auto span=[](const wchar_t *s){return reinterpret_cast<x5_wide*>(const_cast<wchar_t*>(s));};
        x5abi::HostCallback host;
        if (!x5_text_add(services_,const_cast<char*>(key),span(v),std::wcslen(v),span(g),std::wcslen(g),span(p),std::wcslen(p)))
            x5xml::ReadScope::reject("Go localization rejected SDK addText");
    }
    void enumerate(std::vector<CvString>& out, const char *pattern) {
        size_t length{};
        x5abi::HostCallback host;
        std::unique_ptr<char,decltype(&std::free)> bytes(x5_enum_files(services_,const_cast<char*>(pattern),&length),std::free);
        if (!bytes) return;
        for (size_t pos=0; pos<length;) {
            const char *name=bytes.get()+pos;
            out.emplace_back(name);
            pos+=std::strlen(name)+1;
        }
    }
    bool modular() const { x5abi::HostCallback host; return x5_host_modular(services_); }
    void message(const char *title, const char *body, bool modal) {
        x5abi::HostCallback host;
        x5_sdk_message(services_, const_cast<char*>(title), const_cast<char*>(body), modal);
    }


    using Digest=std::unique_ptr<char,decltype(&std::free)>;
    std::vector<Digest> digests_;
    char *retainDigest(char *input) {
        x5abi::HostCallback host;
        Digest out{x5_game_digest_v1(input),&std::free};
        if(!out) throw std::runtime_error("invalid SDK digest input");
        digests_.push_back(std::move(out));
        return digests_.back().get();
    }
    void sendLocalGameInfo(const CvWString &name,const CvWString &encoded) {
        x5abi::HostCallback host;
        x5_send_game_info_v1(services_,
            reinterpret_cast<x5_wide*>(const_cast<wchar_t*>(name.c_str())),name.size(),
            reinterpret_cast<x5_wide*>(const_cast<wchar_t*>(encoded.c_str())),encoded.size());
    }
    int playerHost(int op,int value=0) const {
        x5abi::HostCallback host;
        return x5_player_host(services_,op,value);
    }
    void publishIndicatorSize(float onScreen,float offScreen) {
        x5abi::HostCallback host;
        if (!x5_plot_indicator_size(services_,onScreen,offScreen))
            terminal("invalid SDK plot indicator size or lifecycle");
    }
    void publishEngineSetting(const char* name,const char* value) {
        x5abi::HostCallback host;
        if (!x5_engine_setting(services_,const_cast<char*>(name),const_cast<char*>(value)))
            terminal("invalid SDK engine setting or lifecycle");
    }
    bool windowSize(int& width,int& height) {
        x5abi::HostCallback host;
        return x5_window_size(services_,&width,&height)!=0;
    }
    FILE* openGameFile(const char* path,const char* mode) {
        x5abi::HostCallback host;
        if (std::strcmp(mode,"r") && std::strcmp(mode,"rb")) terminal("mod file requested for writing");
        return x5crt::open_read(x5_open_game_file(services_,const_cast<char*>(path)),mode);
    }
    void notify(bool opening) {
        x5abi::HostCallback host;
        if (!x5_host_globals(services_, opening)) terminal("invalid EXE globals lifecycle");
    }
    static void *allocate(size_t n) {
        if (auto *p = std::malloc(n ? n : 1)) return p;
        throw std::bad_alloc{};
    }
    static void *resize(void *p, unsigned n) {
        if (n == 0) { std::free(p); return nullptr; }
        if (auto *v = std::realloc(p, n)) return v;
        throw std::bad_alloc{};
    }
    static unsigned allocation_size(void *p) {
        auto n = p ? x5crt::allocation_size(p) : 0;
        if (n > std::numeric_limits<unsigned>::max()) terminal("SDK allocator size overflow");
        return static_cast<unsigned>(n);
    }
    [[noreturn]] static void unsupported(const char *name) noexcept { terminal(name); }
#include "x5_utility.inc"
};

template<class T> T symbol(void *module, void *base, const char *name) {
    return x5abi::sdk_symbol<T>(module, base, name);
}
}

#ifdef X5_RETAINED_XML_LOADER
void x5_load_session_menu(void *module, void *base, CvGlobals *gc) {
    auto get = symbol<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals17getDLLIFaceNonInlEv");
    auto *owner = static_cast<Utility*>(get(gc));
    if (!owner) throw std::runtime_error("missing SDK utility for retained menu loader");
    owner->loadSessionMenu();
}
#endif

struct x5_globals {
    Utility utility;
#ifdef X5_AND1091
#ifndef X5_SDK_RANGE
    x5platform::Owner platform;
#endif
    CvGlobals *proxy;
    cvInternalGlobals **slot;
#endif
    CvGlobals *gc;
    using Lifecycle = void (*)(CvGlobals *);
    Lifecycle init, uninit, clear_info, reset_names;
    int (*info_id)(const CvGlobals *,const char *,bool);
    CvGame *(*game)(CvGlobals *);
    CvDLLUtilityIFaceBase *(*get)(CvGlobals *);
    void (*set)(CvGlobals *, CvDLLUtilityIFaceBase *);
    int (*turn)(CvGame *);
    x5_globals(void *mod, void *base, uintptr_t host)
        : utility(host,mod,base),
#ifdef X5_AND1091
#ifndef X5_SDK_RANGE
          platform{host},
#endif
          proxy(symbol<CvGlobals *>(mod,base,"gGlobalsProxy")),
          slot(static_cast<cvInternalGlobals**>(x5abi::image_export(mod,base,"gGlobals"))), gc(nullptr),
#else
          gc(symbol<CvGlobals *>(mod, base, "gGlobals")),
#endif
          init(symbol<Lifecycle>(mod, base, "_ZN9CvGlobals4initEv")),
          uninit(symbol<Lifecycle>(mod, base, "_ZN9CvGlobals6uninitEv")),
          clear_info(symbol<Lifecycle>(mod, base, "_ZN9CvGlobals16deleteInfoArraysEv")),
          reset_names(symbol<Lifecycle>(mod,base,"_ZN9CvGlobals23infoTypeFromStringResetEv")),
          info_id(symbol<decltype(info_id)>(mod,base,"_ZNK9CvGlobals20getInfoTypeForStringEPKcb")),
          game(symbol<decltype(game)>(mod, base, "_ZN9CvGlobals14getGamePointerEv")),
          get(symbol<decltype(get)>(mod, base, "_ZN9CvGlobals17getDLLIFaceNonInlEv")),
          set(symbol<decltype(set)>(mod, base, "_ZN9CvGlobals11setDLLIFaceEP21CvDLLUtilityIFaceBase")),
          turn(symbol<decltype(turn)>(mod, base, "_ZN6CvGame11getGameTurnEv")) {}
};

extern "C" x5_globals *x5_globals_bind_v1(void *mod, void *base, uintptr_t services, const char *assets, const char *cache, x5_failure *err) {
    try {
        x5abi::SDKScope guard;
        auto h = std::make_unique<x5_globals>(mod, base, services);
#ifdef X5_AND1091
        if (*h->slot || !assets || !cache) throw std::runtime_error("invalid SDK platform attachment");
#ifdef X5_SDK_RANGE
        h->utility.bindRoots(services,assets,cache);
#endif
        h->set(h->proxy, &h->utility);
        try {
            h->gc=symbol<CvGlobals*>(mod,base,"gGlobals");
#ifndef X5_SDK_RANGE
            h->platform.bind(mod,base,assets,cache);
#endif
            h->utility.bindEngine();
        } catch (...) {
            h->set(h->proxy,nullptr);
            throw;
        }
#else
        if (h->get(h->gc) || h->game(h->gc)) throw std::runtime_error("GameCore is already in use");
        h->set(h->gc, &h->utility);
#endif
        if (h->get(h->gc) != &h->utility) terminal("SDK did not bind EXE utility");
        return h.release();
    } catch (const std::exception& e) { std::snprintf(err->text, sizeof(err->text), "%s", e.what()); }
    catch (...) { std::snprintf(err->text, sizeof(err->text), "unexpected bind failure"); }
    return nullptr;
}
extern "C" int x5_globals_init_v1(x5_globals *h, x5_failure *) {
    x5abi::SDKScope guard;
    try {
        h->init(h->gc);
        h->utility.globalsReady();
        if (!h->game(h->gc)) terminal("GC.init returned without a CvGame");
        return 1;
    } catch (const std::exception& e) { terminal(e.what()); }
    catch (...) { terminal("partial GC.init"); }
}
extern "C" int x5_globals_turn_v1(x5_globals *h, int32_t *out, x5_failure *err) {
    x5abi::SDKScope guard;
    try {
        auto *g = h->game(h->gc);
        if (!g) throw std::runtime_error("no SDK game");
        *out = h->turn(g);
        return 1;
    } catch (const std::exception& e) { std::snprintf(err->text, sizeof(err->text), "%s", e.what()); }
    catch (...) { std::snprintf(err->text, sizeof(err->text), "SDK turn read failed"); }
    return 0;
}
extern "C" void x5_globals_uninit_v1(x5_globals *h) {
    x5abi::SDKScope guard;
    try {
#ifdef X5_RETAINED_XML_LOADER
        h->utility.releaseSessionMenu(h->gc);
#endif
#if (defined(X5_AND1091) && !defined(X5_SDK_RANGE)) || defined(X5_SHARED_GAMEFONT_SLOTS)
        h->utility.cleanTGA();
#endif
        h->uninit(h->gc); h->utility.detachFinders(); if (h->game(h->gc)) terminal("CvGame survived uninit"); }
    catch (const std::exception& e) { terminal(e.what()); }
    catch (...) { terminal("partial GC.uninit"); }
}
extern "C" void x5_globals_clear_info_v1(x5_globals *h,const char *witness) {
    x5abi::SDKScope guard;
    try {
        h->clear_info(h->gc);
        h->reset_names(h->gc);
        if (witness && h->info_id(h->gc,witness,true) != -1) terminal("SDK retained an Info name after reset");
    }
    catch (...) { terminal("partial GC.deleteInfoArrays"); }
}
extern "C" void x5_globals_detach_v1(x5_globals *h) {
    x5abi::SDKScope guard;
    try {
        if (h->game(h->gc) || h->get(h->gc) != &h->utility) terminal("foreign globals at detach");
#ifdef X5_AND1091
        h->set(h->proxy,nullptr);
        if (*h->slot) terminal("SDK globals survived detach");
#else
        h->set(h->gc, nullptr);
        if (h->get(h->gc)) terminal("utility survived detach");
#endif
        delete h;
    } catch (...) { terminal("incomplete detach"); }
}
