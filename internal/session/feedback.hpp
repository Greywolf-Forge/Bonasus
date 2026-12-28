#pragma once
#include "../gamecore/environment.hpp"
#include "CvGameCoreDLL.h"
#include "CvDLLInterfaceIFaceBase.h"
#include "players.h"
#include "world_builder.h"
#include "minimap.h"
#include "replay.h"
#include "transport.h"
#include "diplomacy.h"
#include "hud.h"
#include "audio.h"
#include "form.h"
#include "selection.h"
#include "city_selection.h"
#include "city_nodes.h"
#include "camera.h"
#include "ground_input.h"
#include "plot_list.h"
#include "CvPopupInfo.h"
#include "CvGameAI.h"
extern "C" int x5_host_return_menu(uintptr_t,int,char*);
extern "C" int x5_popup_target(uintptr_t,int,int,int);
#include "info_bridge.hpp"
#include "CvPlayerAI.h"
#include <cstdio>
#include <cstdlib>
extern "C" int x5_interface_dirty(uintptr_t,int32_t,int32_t,int32_t);
namespace x5iface {
class Feedback final : public CvDLLInterfaceIFaceBase {
    uintptr_t owner;
    void *module,*base;
    template<class T> T *selected(bool city,const char *get) {
        int32_t ownerID=0,id=0;
        {x5abi::HostCallback host;if(!x5_selection_ref(owner,city,&ownerID,&id))return nullptr;}
        auto &player=x5info::symbol<CvPlayerAI&(*)(PlayerTypes)>(module,base,
                         "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(static_cast<PlayerTypes>(ownerID));
        return x5info::symbol<T*(*)(const CvPlayer*,int)>(module,base,get)(&player,id);
    }
    CvUnit *selectedUnit(){return selected<CvUnit>(false,"_ZNK8CvPlayer7getUnitEi");}
    bool hasCity(CvCity *city) {
        if(!city)return false;
        auto player=x5info::symbol<PlayerTypes(*)(const CvCity*)>(module,base,"_ZNK6CvCity8getOwnerEv")(city);
        auto id=x5info::symbol<int(*)(const CvCity*)>(module,base,"_ZNK6CvCity5getIDEv")(city);
        x5abi::HostCallback callback;
        return x5_has_selected_city(owner,player,id)!=0;
    }
    CvCity *selectedCity(){return selected<CvCity>(true,"_ZNK8CvPlayer7getCityEi");}
    void minimapColor(MinimapModeTypes mode,int x,int y,ColorTypes id,float alpha) {

        int receiver;
        {x5abi::HostCallback host;receiver=x5_main_minimap(owner);}
        if(!receiver)return;
        auto *gc=x5info::symbol<CvGlobals*>(module,base,"gGlobals");
        auto& info=x5info::symbol<CvColorInfo&(*)(CvGlobals*,ColorTypes)>(module,base,
            "_ZN9CvGlobals12getColorInfoE10ColorTypes")(gc,id);
        const auto& rgba=x5info::symbol<const NiColorA&(*)(const CvColorInfo*)>(module,base,
            "_ZNK11CvColorInfo8getColorEv")(&info);

        if(receiver==2){x5abi::HostCallback host;x5_minimap_color(owner,mode,x,y,rgba.r,rgba.g,rgba.b,rgba.a,alpha);}
    }
    bool waitingForPlayerDecision() {


        auto *gc=x5info::symbol<CvGlobals*>(module,base,"gGlobals");
        auto &g=x5info::symbol<CvGameAI&(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals7getGameEv")(gc);
        auto id=x5info::symbol<PlayerTypes(*)(const CvGame*)>(module,base,"_ZNK6CvGame15getActivePlayerEv")(&g);
        if(id==NO_PLAYER)return false;
        auto &player=x5info::symbol<CvPlayerAI&(*)(PlayerTypes)>(module,base,"_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(id);
        auto &popups=x5info::symbol<const CvPopupQueue&(*)(const CvPlayer*)>(module,base,"_ZNK8CvPlayer9getPopupsB5cxx11Ev")(&player);
        if(!popups.empty())return true;
        return !x5info::symbol<const CvDiploQueue&(*)(const CvPlayer*)>(module,base,"_ZNK8CvPlayer12getDiplomacyB5cxx11Ev")(&player).empty();
    }
    bool actionAllowed(int action, CvPlot* plot, bool testVisible) {
        auto *gc = x5info::symbol<CvGlobals*>(module, base, "gGlobals");
        auto &game = x5info::symbol<CvGameAI&(*)(CvGlobals*)>(module, base, "_ZN9CvGlobals7getGameEv")(gc);
        return x5info::symbol<bool(*)(const CvGame*,int,CvPlot*,bool,bool)>(
            module,base,"_ZNK6CvGame15canHandleActionEiP6CvPlotbb")(&game,action,plot,testVisible,false);
    }
    bool modeAllowed(InterfaceModeTypes mode, CvSelectionGroup *group) {
        if (mode == NO_INTERFACEMODE) return false;
        auto *gc=x5info::symbol<CvGlobals*>(module,base,"gGlobals");
        auto &rows=x5info::symbol<std::vector<CvInterfaceModeInfo*>&(*)(CvGlobals*)>(
            module,base,"_ZN9CvGlobals20getInterfaceModeInfoEv")(gc);
        if (int(mode)<0 || size_t(mode)>=rows.size() || !rows[mode])
            throw std::runtime_error("interface mode outside active SDK catalog");
        auto mission=x5info::symbol<int(*)(const CvInterfaceModeInfo*)>(
            module,base,"_ZNK19CvInterfaceModeInfo14getMissionTypeEv")(rows[mode]);
        if (mission == NO_MISSION) return true;
        if (!group) throw std::runtime_error("SDK interface mode mission requires a selection group");
        return x5info::symbol<bool(*)(CvSelectionGroup*,InterfaceModeTypes)>(
            module,base,"_ZN16CvSelectionGroup18canDoInterfaceModeE18InterfaceModeTypes")(group,mode);
    }
    CvGameAI& selectionGame() {
        auto *gc=x5info::symbol<CvGlobals*>(module,base,"gGlobals");
        return x5info::symbol<CvGameAI&(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals7getGameEv")(gc);
    }
    CvUnit* plotUnit(const CvPlot *plot,int index) {
        return x5info::symbol<CvUnit*(*)(const CvGame*,const CvPlot*,int)>(
            module,base,"_ZNK6CvGame11getPlotUnitEPK6CvPloti")(&selectionGame(),plot,index);
    }
    void selectSDKGroup(CvUnit *unit,bool shift,bool ctrl,bool alt) {
        x5info::symbol<void(*)(const CvGame*,CvUnit*,bool,bool,bool)>(
            module,base,"_ZNK6CvGame11selectGroupEP6CvUnitbbb")(&selectionGame(),unit,shift,ctrl,alt);
    }


    void selectSDKPlot(CvPlot *plot) {
        x5info::symbol<void(*)(const CvGame*,CvPlot*)>(
            module,base,"_ZNK6CvGame9selectAllEP6CvPlot")(&selectionGame(),plot);
    }
    CvPlot *selectionPlot() {
        if(auto *c=selectedCity())return x5info::symbol<CvPlot*(*)(const CvCity*)>(module,base,"_ZNK6CvCity4plotEv")(c);
        if(auto *u=selectedUnit())return x5info::symbol<CvPlot*(*)(const CvUnit*)>(module,base,"_ZNK6CvUnit4plotEv")(u);
        return nullptr;
    }
    bool hudControl(int op,int value=0) {
        x5abi::HostCallback host;return x5_hud_control(owner,op,value);
    }
    bool focus(int op,int value=0) {
        {
            x5abi::HostCallback scope;
            const bool prefix=x5_sp_input_focus(owner,op,value);
            if(op!=X5_FOCUS || prefix)return prefix;
        }


        if(auto *unit=selectedUnit()){
            auto *group=x5info::symbol<CvSelectionGroup*(*)(const CvUnit*)>(module,base,"_ZNK6CvUnit8getGroupEv")(unit);
            if(!group)throw std::runtime_error("selected unit has no group");
            if(x5info::symbol<bool(*)(CvSelectionGroup*)>(module,base,"_ZN16CvSelectionGroup6isBusyEv")(group))return true;
        }
        const auto humans=x5info::symbol<int(*)(const CvGame*)>(module,base,"_ZNK6CvGame27countNumHumanGameTurnActiveEv")(&selectionGame());
        if(humans!=0)return false;

        return x5info::symbol<GameStateTypes(*)(const CvGame*)>(module,base,"_ZNK6CvGame12getGameStateEv")(&selectionGame())!=GAMESTATE_OVER;
    }
    void enqueue(CvPopupInfo *popup,PlayerTypes player,bool immediate,bool front){
        if(!popup)return;
        auto destroy=x5info::symbol<void(*)(CvPopupInfo*)>(module,base,"_ZN11CvPopupInfoD0Ev");
        std::unique_ptr<CvPopupInfo,decltype(destroy)> owned(popup,destroy);
        auto *gc=x5info::symbol<CvGlobals*>(module,base,"gGlobals");
        auto &g=x5info::symbol<CvGameAI&(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals7getGameEv")(gc);
        int active=x5info::symbol<PlayerTypes(*)(const CvGame*)>(module,base,"_ZNK6CvGame15getActivePlayerEv")(&g);
        int count=x5info::symbol<int(*)(CvGlobals*)>(module,base,"_ZN9CvGlobals14getMAX_PLAYERSEv")(gc);
        int target;
        {x5abi::HostCallback host;target=x5_popup_target(owner,player,active,count);}
        if(target<0)return;
        auto &p=x5info::symbol<CvPlayerAI&(*)(PlayerTypes)>(module,base,"_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(static_cast<PlayerTypes>(target));
        if(!x5info::symbol<bool(*)(const CvPlayer*)>(module,base,"_ZNK8CvPlayer7isHumanEv")(&p))return;
        if(immediate) {
            x5abi::HostCallback host;
            if(!x5_form_immediate(owner,owned.get(),&p,target))throw std::runtime_error("immediate native popup failed");
            return;
        }
        x5info::symbol<void(*)(CvPlayer*,CvPopupInfo*,bool)>(module,base,"_ZN8CvPlayer8addPopupEP11CvPopupInfob")(&p,owned.release(),front);
    }
#include "form_fields.hpp"
    int plotColumn(int op,int delta=0){x5abi::HostCallback host;return x5_plot_column(owner,op,delta);}
    uintptr_t selection(int op,void *arg=nullptr,int flags=0){
        x5abi::HostCallback host;return x5_selection_call(owner,op,arg,flags);
    }
    void citySelection(int operation,CvCity *city=nullptr,bool option=false) {
        x5abi::HostCallback host;
        x5_change_city(owner,operation,city,option);
    }
    void displayedPopups(CvPopupQueue& out) {
        out.clear();
        x5abi::HostCallback host;
        for(size_t i=0;;++i){
            auto *info=static_cast<CvPopupInfo*>(x5_form_info(owner,i));
            if(!info)break;
            out.push_back(info);
        }
    }
    int playerHost(int op,int value){
        x5abi::HostCallback host;return x5_player_host(owner,op,value);
    }
    bool dirty(InterfaceDirtyBits bit,bool set,bool value) {
        x5abi::HostCallback host;
        if(bit<0 || bit>=NUM_INTERFACE_DIRTY_BITS)unsupported("invalid SDK dirty bit");
        return x5_interface_dirty(owner,static_cast<int32_t>(bit),set,value)!=0;
    }
    [[noreturn]] static void unsupported(const char *method) noexcept {
        std::fprintf(stderr,"X5 unsupported SDK interface: %s\n",method);
        std::fflush(stderr);std::_Exit(70);
    }
public:
    Feedback(uintptr_t token,void *mod,void *origin):owner(token),module(mod),base(origin){}
#include "x5_interface.inc"
};
}
