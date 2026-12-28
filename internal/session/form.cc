//go:build bts319 && linux && amd64 && cgo

#include "form.h"
#include "world_bridge.hpp"
#include "CvDLLButtonPopup.h"
#include "CvPopupInfo.h"
#include "CvPlayerAI.h"
#include "CvGameAI.h"
#include "CvPopupReturn.h"
#include <memory>

namespace {
CvDLLButtonPopup &dispatcher(const x5world::Session& s) {
    return s.get<CvDLLButtonPopup&(*)()>("_ZN16CvDLLButtonPopup11getInstanceEv")();
}


CvPopup *form(x5_popup_call *v) {
    if(!v || !v->info) throw std::runtime_error("invalid native popup owner");
    return reinterpret_cast<CvPopup*>(v);
}
}
extern "C" int x5_immediate_copy(void *mod,void *base,void *incoming,x5_popup_call *out,x5_failure *e) {
    return x5world::run(mod,base,e,[&](const x5world::Session &s) {
        auto* original=static_cast<CvPopupInfo*>(incoming);
        auto ctor=s.get<void(*)(CvPopupInfo*,ButtonPopupTypes,int,int,int,int,bool,bool)>("_ZN11CvPopupInfoC1E16ButtonPopupTypesiiiibb");
        auto assign=s.get<const CvPopupInfo&(*)(CvPopupInfo*,const CvPopupInfo&)>("_ZN11CvPopupInfoaSERKS_");
        auto mark=s.get<void(*)(CvPopupInfo*,bool)>("_ZN11CvPopupInfo16setPendingDeleteEb");
        auto destroy=s.get<void(*)(CvPopupInfo*)>("_ZN11CvPopupInfoD0Ev");
        auto getKind=s.get<ButtonPopupTypes(*)(const CvPopupInfo*)>("_ZNK11CvPopupInfo18getButtonPopupTypeEv");
        auto *copy=static_cast<CvPopupInfo*>(::operator new(sizeof(CvPopupInfo)));
        try {ctor(copy,BUTTONPOPUP_TEXT,-1,-1,-1,0,false,false);}
        catch(...) {::operator delete(copy);throw;}
        std::unique_ptr<CvPopupInfo,decltype(destroy)> owned(copy,destroy);
        mark(original,true);assign(copy,*original);
        out->kind=getKind(copy);out->script=out->kind==BUTTONPOPUP_PYTHON_SCREEN;
        out->info=owned.release();
    });
}
extern "C" int x5_make_menu_v1(void *mod,void *base,x5_popup_call *call,x5_failure *f) {
    return x5world::run(mod,base,f,[&](const x5world::Session&s){
        auto &g=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto id=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&g);
        if(id==NO_PLAYER)return;
        auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(id);
        if(!s.get<bool(*)(const CvPlayer*)>("_ZNK8CvPlayer7isHumanEv")(&player))return;
        auto ctor=s.get<void(*)(CvPopupInfo*,ButtonPopupTypes,int,int,int,int,bool,bool)>(
            "_ZN11CvPopupInfoC1E16ButtonPopupTypesiiiibb");
        auto *info=static_cast<CvPopupInfo*>(::operator new(sizeof(CvPopupInfo)));
        try {ctor(info,BUTTONPOPUP_MAIN_MENU,-1,-1,-1,0,false,false);}
        catch(...){::operator delete(info);throw;}
        call->player=&player;call->owner=id;call->info=info;call->kind=BUTTONPOPUP_MAIN_MENU;
    });
}
extern "C" int x5_form_launch_v1(void *mod,void *base,x5_popup_call *v,int *kept,x5_failure *f){
    return x5world::run(mod,base,f,[&](const x5world::Session&s){
        auto *target=form(v);
        *kept=s.get<bool(*)(CvDLLButtonPopup*,CvPopup*,CvPopupInfo&)>(
            "_ZN16CvDLLButtonPopup17launchButtonPopupEP7CvPopupR11CvPopupInfo")(
                &dispatcher(s),target,*static_cast<CvPopupInfo*>(v->info));
    });
}
extern "C" int x5_active_minimize_popups(void *mod, void *base, int *value, x5_failure *f) {
    return x5world::run(mod, base, f, [&](const x5world::Session &s) {
        auto &game = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
        const auto id = s.get<PlayerTypes (*)(const CvGame *)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        *value = 0;
        if (id == NO_PLAYER) return;
        auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(id);
        *value = s.get<bool (*)(const CvPlayer *, PlayerOptionTypes)>("_ZNK8CvPlayer8isOptionE17PlayerOptionTypes")(
            &player, PLAYEROPTION_MINIMIZE_POP_UPS);
    });
}
extern "C" int x5_form_focus_v1(void *mod,void *base,x5_popup_call *v,x5_failure *f){
    return x5world::run(mod,base,f,[&](const x5world::Session&s){
        s.get<void(*)(CvDLLButtonPopup*,CvPopup*,CvPopupInfo&)>(
            "_ZN16CvDLLButtonPopup7OnFocusEP7CvPopupR11CvPopupInfo")(
                &dispatcher(s),form(v),*static_cast<CvPopupInfo*>(v->info));
    });
}
extern "C" int x5_form_reply_v3(void *mod,void *base,x5_popup_call *v,int32_t id,
                                const x5_form_edit_v1 *edits,size_t count,
                                const x5_wide *text,size_t units,
                                const x5_form_check_v1 *checks,size_t checkCount,x5_failure *f){
    return x5world::run(mod,base,f,[&](const x5world::Session&s){
        PopupReturn response;
        response.setButtonClicked(id);
        for (size_t i=0; i<checkCount; ++i) {
            if (checks[i].group<0) throw std::runtime_error("invalid popup checkbox group");
            response.setCheckboxBitfield(checks[i].bits,checks[i].group);
        }
        for (size_t i=0; i<count; ++i) {
            const auto &edit=edits[i];
            if (edit.group<0 || edit.length>units)
                throw std::runtime_error("invalid popup edit extent");
            CvWString value;
            if (edit.length) {
                value.assign(reinterpret_cast<const wchar_t*>(text),edit.length);
                text+=edit.length;
                units-=edit.length;
            }
            response.setEditBoxString(value,edit.group);
        }
        if (units) throw std::runtime_error("unclaimed popup edit text");
        s.get<void(*)(CvDLLButtonPopup*,CvPopup*,PopupReturn*,CvPopupInfo&)>(
            "_ZN16CvDLLButtonPopup11OnOkClickedEP7CvPopupP11PopupReturnR11CvPopupInfo")(
                &dispatcher(s),form(v),&response,*static_cast<CvPopupInfo*>(v->info));
    });
}
