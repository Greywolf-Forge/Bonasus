//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "engine.h"
#include "camera.h"
#include "globe.h"
#include "replay.h"
#include "ship_actions.h"
#include "fog_map.h"
#include "plot_layers.h"
#include "trigger.h"
#include "wall.h"
#include "tile_art.h"
#include "river.h"
#include "bridge_edges.h"
#include "region.h"
#include "ground_input.h"
#include "signs.h"
#include "CvDLLEngineIFaceBase.h"
#include "CvGameAI.h"
#include "CvGameTextMgr.h"
#include "CvPlayerAI.h"
#include "CvMap.h"
#include <cmath>
#include <cstdlib>
#include <cstring>

namespace {
class Engine final : public CvDLLEngineIFaceBase {
    uintptr_t token;
    x5world::Session sdk;
    using Map = CvMap& (*)(CvGlobals*);
    using Extent = float (*)(CvMap*);
    Map currentMap;
    Extent widthCoords, heightCoords;
    void dimensions(float& width,float& height) {
        auto& map=currentMap(sdk.gc);
        const float w=widthCoords(&map), h=heightCoords(&map);


        if (!(w>0 && h>0 && std::isfinite(w) && std::isfinite(h)))
            throw std::runtime_error("active SDK map has no valid landscape dimensions");
        width=w; height=h;
    }
    float height(const NiPoint3 &point, bool clamp) {
        x5abi::HostCallback callback;
        float z;
        if (!x5_engine_height(token, point.x, point.y, point.z, clamp, &z))
            throw std::runtime_error("active landscape height query failed");
        return z;
    }
    void mark(int op,int layer,int x=0,int y=0,int style=0,const NiColorA* c=nullptr) {
        x5abi::HostCallback callback;
        if(!x5_plot_mark(token,op,x,y,style,layer,c?c->r:0,c?c->g:0,c?c->b:0,c?c->a:0))
            throw std::runtime_error("Engine landscape mark failed");
    }
    void autosave(bool initial) {
        x5abi::HostCallback callback;
        if (!x5_engine_autosave(token, initial))
            throw std::runtime_error("engine AutoSave failed");
    }
    void finishTurn() {
        x5abi::HostCallback callback;
        if (!x5_engine_turn(token)) throw std::runtime_error("engine turn publication failed");
    }
    bool dirty(EngineDirtyBits bit, bool set, bool value) {
        if (bit < 0 || bit >= NUM_ENGINE_DIRTY_BITS)
            throw std::runtime_error("invalid engine dirty bit");
        x5abi::HostCallback callback;
        return x5_engine_dirty(token, bit, set, value) != 0;
    }
    [[noreturn]] void unsupported(const char *method) {
        throw std::runtime_error(std::string("unsupported SDK engine method: ") + method);
    }

  public:
    Engine(uintptr_t host,void* module,void* base)
        : token(host), sdk(module,base), currentMap(sdk.get<Map>("_ZN9CvGlobals6getMapEv")),
          widthCoords(sdk.get<Extent>("_ZN5CvMap14getWidthCoordsEv")),
          heightCoords(sdk.get<Extent>("_ZN5CvMap15getHeightCoordsEv")) {
        x5abi::HostCallback callback;
        if(!x5_engine_selection_lifetime(token,1))throw std::runtime_error("Engine selection constructor failed");
    }
    ~Engine() {
        x5abi::HostCallback callback;
        x5_engine_selection_lifetime(token,0);
    }
#include "x5_engine.inc"
};
}

CvDLLEngineIFaceBase *x5_engine_new(uintptr_t token,void* module,void* base) { return new Engine(token,module,base); }
void x5_engine_delete(CvDLLEngineIFaceBase *engine) { delete static_cast<Engine *>(engine); }

extern "C" int x5_save_moment_v1(void *mod, void *base, x5_save_moment *out, x5_failure *f) {
    return x5world::run(mod, base, f, [&](const x5world::Session &s) {
        auto &g = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
        out->turn = s.get<int (*)(CvGame *)>("_ZN6CvGame11getGameTurnEv")(&g);
        out->slice = s.get<int (*)(const CvGame *)>("_ZNK6CvGame12getTurnSliceEv")(&g);
        out->multiplayer = s.get<bool (*)(const CvGame *)>("_ZNK6CvGame17isGameMultiPlayerEv")(&g);
        auto count = s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
        auto get =
            s.get<CvPlayerAI &(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes");
        auto units = s.get<int (*)(const CvPlayer *)>("_ZNK8CvPlayer11getNumUnitsEv");
        for (int i = 0; i < count; ++i)
            if (units(&get(PlayerTypes(i))) != 0) {
                out->has_units = 1;
                break;
            }
    });
}



extern "C" int x5_hud_status_v1(void *mod, void *base, x5_hud_status *out, x5_failure *f) {
    return x5world::run(mod, base, f, [&](const x5world::Session &s) {
        auto &game = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto active = s.get<PlayerTypes (*)(const CvGame *)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        auto &mgr = s.get<CvGameTextMgr &(*)()>("_ZN13CvGameTextMgr11GetInstanceEv")();
        using Read = void (*)(CvGameTextMgr *, CvWString &);
        CvWString timer, center;
        s.get<Read>("_ZN13CvGameTextMgr16getTurnTimerTextER9CvWString")(&mgr, timer);
        if (active != NO_PLAYER) {
            if (active < 0 || active >= s.playerCount())
                throw std::runtime_error("invalid active HUD player");
            s.get<Read>("_ZN13CvGameTextMgr22getInterfaceCenterTextER9CvWString")(&mgr, center);
        }
        *out = {nullptr, timer.size(), center.size()};
        if (timer.empty() && center.empty())
            return;
        if (timer.size() > SIZE_MAX / sizeof(x5_wide) - center.size())
            throw std::length_error("SDK HUD status is too long");
        out->data = static_cast<x5_wide *>(std::malloc((timer.size() + center.size()) * sizeof(x5_wide)));
        if (!out->data)
            throw std::bad_alloc();
        std::memcpy(out->data, timer.data(), timer.size() * sizeof(x5_wide));
        std::memcpy(out->data + timer.size(), center.data(), center.size() * sizeof(x5_wide));
    });
}

extern "C" int x5_turn_date_v1(void *mod, void *base, int32_t turn, int save, x5_wide **text, size_t *size,
                               x5_failure *f) {
    return x5world::run(mod, base, f, [&](const x5world::Session &s) {
        auto &mgr = s.get<CvGameTextMgr &(*)()>("_ZN13CvGameTextMgr11GetInstanceEv")();
        CvWString date;
        s.get<void (*)(CvGameTextMgr *, CvWString &, int, bool)>(
            "_ZN13CvGameTextMgr10setTimeStrER9CvWStringib")(&mgr, date, turn, save != 0);
        if (date.empty())
            throw std::runtime_error("SDK produced empty turn date");
        *size = date.size();
        auto *copy = static_cast<x5_wide *>(std::malloc(*size * sizeof(x5_wide)));
        if (!copy)
            throw std::bad_alloc();
        std::memcpy(copy, date.data(), *size * sizeof(x5_wide));
        *text = copy;
    });
}

extern "C" int x5_engine_scene_v1(void *mod,void *base,int *graphics,x5_failure *f){
    return x5world::run(mod,base,f,[&](const x5world::Session& s){
        *graphics=s.get<bool(*)(const CvGlobals*)>("_ZNK9CvGlobals21IsGraphicsInitializedEv")(s.gc);
    });
}
