//go:build bts319 && linux && amd64 && cgo
#include "world_bridge.hpp"
#include "hud_queries.h"
#include "CvGameAI.h"
#include "CvCity.h"
#include "CvDLLUtilityIFaceBase.h"
#include "CvDLLInterfaceIFaceBase.h"
extern "C" int x5_hud_sdk_query(void* module,void* base,int query,int32_t index,int32_t* result,x5_failure* failure){
    return x5world::run(module,base,failure,[&](const x5world::Session& s){
        if(query==X5_HUDQ_HIGHLIGHT){*result=END_TURN_OVER_HIGHLIGHT;return;}
        if(query==X5_HUDQ_MIRRORS || (query>=X5_HUDQ_ORDER_COUNT && query<=X5_HUDQ_ORDER_SAVE)){
            auto *utility=s.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
            auto *iface=utility->getInterfaceIFace();
            if(query==X5_HUDQ_MIRRORS){*result=iface->mirrorsSelectionGroup();return;}
            auto *city=iface->getHeadSelectedCity();
            if(query==X5_HUDQ_ORDER_COUNT){
                *result=city?s.get<int(*)(const CvCity*)>("_ZNK6CvCity18getNumOrdersQueuedEv")(city):0;
                return;
            }
            if(!city){*result=query==X5_HUDQ_ORDER_SAVE?0:-1;return;}

            auto order=s.get<OrderData(*)(const CvCity*,int)>("_ZNK6CvCity12getOrderDataEi")(city,index);
            switch(query){
            case X5_HUDQ_ORDER_KIND:*result=order.eOrderType;break;
            case X5_HUDQ_ORDER_DATA1:*result=order.iData1;break;
            default:*result=order.bSave;break;
            }
            return;
        }
        auto& game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        if(s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game)==NO_PLAYER)
            throw std::runtime_error("HUD query has no active SDK player");
        if(query==X5_HUDQ_PREPARE_ACTIONS){
            s.get<void(*)(const CvGame*)>("_ZNK6CvGame16setupActionCacheEv")(&game);
            return;
        }
        if(query==X5_HUDQ_END_STATE){
            *result=s.get<EndTurnButtonStates(*)(const CvGame*)>("_ZNK6CvGame15getEndTurnStateEv")(&game);return;
        }
        const char* symbol=nullptr;
        switch(query){
        case X5_HUDQ_RETURN:symbol="_ZNK6CvGame19shouldDisplayReturnEv";break;
        case X5_HUDQ_WAIT_OTHERS:symbol="_ZNK6CvGame26shouldDisplayWaitingOthersEv";break;
        case X5_HUDQ_END:symbol="_ZNK6CvGame20shouldDisplayEndTurnEv";break;
        case X5_HUDQ_WAIT_YOU:symbol="_ZNK6CvGame23shouldDisplayWaitingYouEv";break;
        case X5_HUDQ_END_BUTTON:symbol="_ZNK6CvGame26shouldDisplayEndTurnButtonEv";break;
        case X5_HUDQ_FLAG:symbol="_ZNK6CvGame17shouldDisplayFlagEv";break;
        case X5_HUDQ_UNIT_MODEL:symbol="_ZNK6CvGame22shouldDisplayUnitModelEv";break;
        case X5_HUDQ_RESEARCH:symbol="_ZNK6CvGame25shouldShowResearchButtonsEv";break;
        default:throw std::runtime_error("invalid CvGame HUD query");
        }
        *result=s.get<bool(*)(const CvGame*)>(symbol)(&game);
    });
}

extern "C" int x5_flash_domain(void* mod,void* base,int32_t* last,x5_failure* f){
    return x5world::run(mod,base,f,[&](const x5world::Session& s){
        *last=s.get<int(*)(const CvGlobals*)>("_ZNK9CvGlobals16getMaxCivPlayersEv")(s.gc);
    });
}
