//go:build bts319 && linux && amd64 && cgo

#include "../gamecore/environment.hpp"
#include "CvGameCoreDLL.h"
#include "CvCity.h"
#include "CvUnit.h"
#include "CvPlot.h"
#include "CvDLLPlotBuilderIFaceBase.h"
#include "plot_builder.h"
#include "entities.h"
#include "coordinates.hpp"
#include "river.h"
#include "plot_scene.h"
#include "battle.h"

namespace {
class Entities final : public CvDLLPlotBuilderIFaceBase {
    uintptr_t host;
    x5world::CoordinateReaders<CvPlot> xy;
    void missing(const char *method) const {
        x5abi::HostCallback callback;
        x5_entity_missing(host,const_cast<char*>(method));
    }
    int update(const void *value,int op,int arg=0,int arg2=0) const {
        x5abi::HostCallback callback;
        return x5_entity_update(host,const_cast<void*>(value),op,arg,arg2);
    }
    void motion(CvUnitEntity *entity,int operation,int mission,const CvPlot *plot=nullptr,float seconds=0,bool combat=false) {
        if ((operation==X5_M_MOVE || operation==X5_M_QUEUE) && !plot) {
            missing("movement notification without a plot"); return;
        }
        const int x=plot?xy.x(plot):-1, y=plot?xy.y(plot):-1;
        x5abi::HostCallback callback;
        x5_entity_motion(host,entity,operation,mission,x,y,seconds,combat);
    }
    void attach(CvDLLEntity *sdk,int kind) {
        if (!sdk || sdk->getEntity()) { missing("attach to a null or already bound SDK object"); return; }
        x5abi::HostCallback callback;
        sdk->setEntity(static_cast<CvEntity*>(x5_entity_create(host,reinterpret_cast<uintptr_t>(sdk),kind)));
    }
public:
    Entities(uintptr_t h,void *mod,void *base):host(h),xy(x5world::plotCoordinates(mod,base)){}
    CvPlotBuilder *create() override {x5abi::HostCallback callback;return static_cast<CvPlotBuilder*>(x5_pb_create(host));}
    void init(CvPlotBuilder *handle,CvPlot *plot) override {x5abi::HostCallback callback;x5_pb_init(host,handle,reinterpret_cast<uintptr_t>(plot));}
    void destroy(CvPlotBuilder *&holder,bool safe) override {
        auto *entity=reinterpret_cast<CvEntity*>(holder);destroyEntity(entity,safe);holder=reinterpret_cast<CvPlotBuilder*>(entity);
    }
    void createCityEntity(CvCity *city) override {attach(city,X5_CITY);}
    void createUnitEntity(CvUnit *unit) override {attach(unit,X5_UNIT);}
    void destroyEntity(CvEntity *&entity,bool safe) override {
        if (!entity) return;
        x5abi::HostCallback callback;
        const int kind=x5_entity_destroy(host,entity);
        if (kind && (safe || kind==X5_CITY || kind==X5_PLOT_PARENT)) entity=nullptr;
    }
    void setupFloodPlains(CvRiver *river) override {
        if (river) {x5abi::HostCallback callback;if(!x5_river_flood(host,river)) missing("setupFloodPlains with an unknown river");return;}

        update(nullptr,X5_E_RIVER_NULL);
    }
    bool IsSelected(const CvEntity *e) const override {return update(e,X5_E_SELECTED);}
    void setVisible(CvEntity *e,bool show) override {update(e,X5_E_VISIBLE,show);}
    void SetPosition(CvUnitEntity *e,const CvPlot *plot) override {
        if (!plot) {missing("SetPosition without an SDK plot");return;}
        update(e,X5_E_POSITION,xy.x(plot),xy.y(plot));
    }
    void showPromotionGlow(CvUnitEntity *e,bool show) override {update(e,X5_E_PROMOTION,show);}
    void updateEnemyGlow(CvUnitEntity *e) override {update(e,X5_E_ENEMY);}
    void updatePromotionLayers(CvUnitEntity *e) override {update(e,X5_E_PROMOTION_LAYERS);}
    bool GetSiegeTower(CvUnitEntity *e) override {return update(e,X5_E_SIEGE_GET);}
    void SetSiegeTower(CvUnitEntity *e,bool show) override {update(e,X5_E_SIEGE_SET,show);}

    void removeEntity(CvEntity *e) override {update(e,X5_E_REMOVE);}
    void addEntity(CvEntity *entity,uint flags) override {
        x5abi::HostCallback callback;
        x5_entity_add(host,entity,static_cast<uint32_t>(flags));
    }
    void setup(CvEntity* entity) override {update(entity,X5_E_SETUP);}
    void updatePosition(CvEntity* p) override {x5abi::HostCallback callback;if(!x5_plot_entity_position(host,p)) missing("updatePosition");}
    void PlayAnimation(CvEntity *entity,AnimationTypes animation,float speed,bool queue,int layer,float start,float end) override {
        x5abi::HostCallback callback;
        x5_entity_animation(host,entity,X5_A_PLAY,static_cast<uint32_t>(animation),speed,queue,layer,start,end);
    }
    void StopAnimation(CvEntity *entity,AnimationTypes animation) override {
        x5abi::HostCallback callback;
        x5_entity_animation(host,entity,X5_A_STOP_SEQUENCE,static_cast<uint32_t>(animation),0,0,0,0,0);
    }
    void StopAnimation(CvEntity *entity) override {
        x5abi::HostCallback callback;
        x5_entity_animation(host,entity,X5_A_STOP,0,0,0,0,0,0);
    }
    void NotifyEntity(CvUnitEntity *entity,MissionTypes mission) override {
        if(mission==MISSION_MULTI_SELECT||mission==MISSION_MULTI_DESELECT)
            update(entity,X5_E_SELECTION_MISSION,int(mission));
        motion(entity,X5_M_NOTIFY,mission);
    }
    void MoveTo(CvUnitEntity *entity,const CvPlot *plot) override {motion(entity,X5_M_MOVE,NO_MISSION,plot);}
    void QueueMove(CvUnitEntity *entity,const CvPlot *plot) override {motion(entity,X5_M_QUEUE,NO_MISSION,plot);}
    void ExecuteMove(CvUnitEntity *entity,float seconds,bool combat) override {motion(entity,X5_M_EXECUTE,NO_MISSION,nullptr,seconds,combat);}
    void AddMission(const CvMissionDefinition *mission) override {
        x5abi::HostCallback callback;
        x5_entity_definition(host,const_cast<CvMissionDefinition*>(mission));
    }
    void RemoveUnitFromBattle(CvUnit *unit) override {
        if(!unit){missing("RemoveUnitFromBattle without a unit");return;}
        motion(unit->getUnitEntity(),X5_M_CANCEL_BATTLE,NO_MISSION);
    }
    void updateGraphicEra(CvUnitEntity *entity,EraTypes previous) override {update(entity,X5_E_GRAPHIC_ERA,previous);}
};
}
CvDLLEntityIFaceBase *x5_entities_new(uintptr_t host,void *mod,void *base){return new Entities(host,mod,base);}
void x5_entities_delete(CvDLLEntityIFaceBase *iface){delete static_cast<Entities*>(iface);}

CvDLLPlotBuilderIFaceBase *x5_plotbuilder_iface(CvDLLEntityIFaceBase *e){return static_cast<Entities*>(e);}
