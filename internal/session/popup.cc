//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "popup.h"
#include "CvGameAI.h"
#include "CvPlayerAI.h"
#include "CvPopupInfo.h"
#include "CvDLLButtonPopup.h"
#include "CvDLLInterfaceIFaceBase.h"
#include "CvDLLWidgetData.h"
#include "CvStructs.h"
#include <algorithm>
#include <memory>

extern "C" int x5_close_screen_widget_type_v1(void){return WIDGET_CLOSE_SCREEN;}

extern "C" int x5_take_screen_v1(void *mod,void *base,int native,x5_popup_call *out,x5_failure *error){
    return x5world::run(mod,base,error,[&](const x5world::Session &s){
        out->owner=NO_PLAYER;
        out->kind=-1;


        auto *dll=s.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
        if(dll->getInterfaceIFace()->isFocused())return;
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto id=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        out->owner=id;
        if(id==NO_PLAYER || s.get<bool(*)(const CvGame*)>("_ZNK6CvGame22getHotPbemBetweenTurnsEv")(&game))return;
        auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(id);
        const auto &fifo=s.get<const CvPopupQueue&(*)(const CvPlayer*)>("_ZNK8CvPlayer9getPopupsB5cxx11Ev")(&player);
        if(fifo.empty())return;
        auto *first=fifo.front();
        if(!first)return;
        if(s.get<bool(*)(const CvPopupInfo*)>("_ZNK11CvPopupInfo16getPendingDeleteEv")(first))return;
        out->kind=s.get<ButtonPopupTypes(*)(const CvPopupInfo*)>("_ZNK11CvPopupInfo18getButtonPopupTypeEv")(first);
        const auto &text=s.get<const CvWString&(*)(const CvPopupInfo*)>("_ZNK11CvPopupInfo7getTextEv")(first);
        out->text=reinterpret_cast<const x5_wide*>(text.c_str());
        out->size=text.size();
        out->script=out->kind==BUTTONPOPUP_PYTHON_SCREEN;
        if(bool(out->script)==bool(native))return;


        auto ctor=s.get<void(*)(CvPopupInfo*,ButtonPopupTypes,int,int,int,int,bool,bool)>(
            "_ZN11CvPopupInfoC1E16ButtonPopupTypesiiiibb");
        auto assign=s.get<const CvPopupInfo&(*)(CvPopupInfo*,const CvPopupInfo&)>("_ZN11CvPopupInfoaSERKS_");
        auto *copy=static_cast<CvPopupInfo*>(::operator new(sizeof(CvPopupInfo)));
        try {ctor(copy,BUTTONPOPUP_TEXT,-1,-1,-1,0,false,false);}
        catch(...) {::operator delete(copy);throw;}
        std::unique_ptr<CvPopupInfo> owned(copy);
        assign(copy,*first);
        out->player=&player;
        out->source=first;
        out->info=owned.release();
    });
}

extern "C" int x5_launch_screen_v1(void *mod,void *base,x5_popup_call *v,x5_failure *error){
    return x5world::run(mod,base,error,[&](const x5world::Session &s){
        if(!v->info||!v->script)throw std::runtime_error("no detached SDK Python screen");
        auto &handler=s.get<CvDLLButtonPopup&(*)()>("_ZN16CvDLLButtonPopup11getInstanceEv")();


        s.get<bool(*)(CvDLLButtonPopup*,CvPopup*,CvPopupInfo&)>(
            "_ZN16CvDLLButtonPopup17launchButtonPopupEP7CvPopupR11CvPopupInfo")(
                &handler,reinterpret_cast<CvPopup*>(v),*static_cast<CvPopupInfo*>(v->info));
    });
}

extern "C" int x5_release_screen_v1(void *mod,void *base,x5_popup_call *v,x5_failure *error){
    return x5world::run(mod,base,error,[&](const x5world::Session &s){
        if(!v->info)throw std::runtime_error("popup presentation already released");
        s.get<void(*)(CvPopupInfo*)>("_ZN11CvPopupInfoD0Ev")(static_cast<CvPopupInfo*>(v->info));
        v->info=nullptr;
    });
}

extern "C" int x5_popup_processed_v1(void *mod,void *base,x5_popup_call *v,int32_t *payload,int32_t *sender,x5_failure *error) {
    return x5world::run(mod,base,error,[&](const x5world::Session &s){
        auto *source=static_cast<CvPopupInfo*>(v->source);
        const auto &queue=s.get<const CvPopupQueue&(*)(const CvPlayer*)>("_ZNK8CvPlayer9getPopupsB5cxx11Ev")(static_cast<CvPlayer*>(v->player));
        if(!source || std::find(queue.begin(),queue.end(),source)==queue.end() ||
           s.get<bool(*)(const CvPopupInfo*)>("_ZNK11CvPopupInfo16getPendingDeleteEv")(source))
            throw std::runtime_error("popup launch lost its original queued descriptor");
        auto mark=s.get<void(*)(CvPopupInfo*,bool)>("_ZN11CvPopupInfo16setPendingDeleteEb");
        auto getGame=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv");
        auto active=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv");
        mark(source,true);
        *payload=active(&getGame(s.gc));
        *sender=active(&getGame(s.gc));
        v->source=nullptr;
    });
}

extern "C" int x5_receive_popup_processed(void *mod,void *base,int32_t payload,x5_failure *error){
    return x5world::run(mod,base,error,[&](const x5world::Session &s){


        if(payload==NO_PLAYER)return;
        if(payload<0 || payload>=s.playerCount())throw std::runtime_error("invalid popup message player");
        auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(static_cast<PlayerTypes>(payload));
        auto *front=s.get<CvPopupInfo*(*)(CvPlayer*)>("_ZN8CvPlayer13popFrontPopupEv")(&player);
        if(front)s.get<void(*)(CvPopupInfo*)>("_ZN11CvPopupInfoD0Ev")(front);
    });
}

extern "C" int x5_close_popup_dispatcher_v1(void *mod,void *base,x5_failure *error){
    return x5world::run(mod,base,error,[&](const x5world::Session &s){
        s.get<void(*)()>("_ZN16CvDLLButtonPopup12freeInstanceEv")();
    });
}

extern "C" int x5_widget_action_v1(void *mod,void *base,int type,int a,int b,int option,
                                   int *handled,int *close,x5_failure *error) {
    return x5_widget_action_v2(mod,base,type,a,b,option,0,handled,close,error);
}
extern "C" int x5_widget_action_v2(void *mod,void *base,int type,int a,int b,int option,int alternate,
                                   int *handled,int *close,x5_failure *error) {
    return x5world::run(mod,base,error,[&](const x5world::Session &s){
        CvWidgetDataStruct data{a,b,option!=0,static_cast<WidgetTypes>(type)};
        auto &widgets=s.get<CvDLLWidgetData&(*)()>("_ZN15CvDLLWidgetData11getInstanceEv")();
        *handled=s.get<bool(*)(CvDLLWidgetData*,CvWidgetDataStruct&)>(
            alternate ? "_ZN15CvDLLWidgetData16executeAltActionER18CvWidgetDataStruct"
                      : "_ZN15CvDLLWidgetData13executeActionER18CvWidgetDataStruct")(&widgets,data);
        *close=!alternate && data.m_eWidgetType==WIDGET_CLOSE_SCREEN;
    });
}
extern "C" int x5_close_widget_dispatcher_v1(void *mod,void *base,x5_failure *error) {
    return x5world::run(mod,base,error,[&](const x5world::Session &s){
        s.get<void(*)()>("_ZN15CvDLLWidgetData12freeInstanceEv")();
    });
}
