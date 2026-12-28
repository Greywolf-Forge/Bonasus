//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "ground_input.h"
#include "camera.h"
#include "CvCity.h"
#include "CvMap.h"
#include "CvSelectionGroup.h"
#include "CvDLLUtilityIFaceBase.h"
#include "CvDLLInterfaceIFaceBase.h"
#include "CvDLLFAStarIFaceBase.h"
#include "FAStarNode.h"
#include <cstdlib>
#include <algorithm>
#include "CvEventReporter.h"
#include "CvGameAI.h"
#include "CvPlayerAI.h"
#include "CvPlot.h"
#include "CvUnit.h"

extern "C" int x5_report_mouse(void *mod, void *base, int event, int x, int y, int *consumed, x5_failure *f) {
    return x5world::run(mod,base,f,[&](const x5world::Session &s){
        auto &r=s.get<CvEventReporter &(*)()>("_ZN15CvEventReporter11getInstanceEv")();
        *consumed=s.get<bool(*)(CvEventReporter*,int,int,int,bool)>("_ZN15CvEventReporter10mouseEventEiiib")(&r,event,x,y,false);
    });
}

extern "C" int x5_pointer_city(void *mod,void *base,uintptr_t address,void **out,x5_failure *f){
    return x5world::run(mod,base,f,[&](const x5world::Session &s){
        auto *city=reinterpret_cast<CvCity*>(address);
        *out=s.get<bool(*)(const CvCity*)>("_ZNK6CvCity13canBeSelectedEv")(city) ? city : nullptr;
    });
}
extern "C" int x5_pointer_select_city(void *mod,void *base,void *city,int ctrl,int alt,int shift,int *selected,x5_failure *f){
    return x5world::run(mod,base,f,[&](const x5world::Session &s){
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        *selected=s.get<bool(*)(const CvGame*,CvCity*,bool,bool,bool)>("_ZNK6CvGame10selectCityEP6CvCitybbb")(&game,static_cast<CvCity*>(city),ctrl,alt,shift);
    });
}

extern "C" int x5_pointer_pick(uintptr_t token,void *mod,void *base,int x,int y,int left_down,x5_pointer_hit *v,x5_failure *f){
    return x5world::run(mod,base,f,[&](const x5world::Session &s){
        NiPoint3 pt{};
        auto *plot=x5_ground_pick(token,mod,base,x,y,pt);
        v->plot=plot;
        if(!plot)return;
        const auto xy = s.plots();
        v->x=xy.x(plot);v->y=xy.y(plot);
        v->point[0]=pt.x;v->point[1]=pt.y;v->point[2]=pt.z;
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        const auto active=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        if(active==NO_PLAYER)return;
        auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(active);
        v->right_menu=s.get<bool(*)(const CvPlayer*,PlayerOptionTypes)>("_ZNK8CvPlayer8isOptionE17PlayerOptionTypes")(&player,PLAYEROPTION_RIGHT_CLICK_MENU);
        auto *city=s.get<CvCity*(*)(const CvPlot*)>("_ZNK6CvPlot11getPlotCityEv")(plot);
        v->city=city;
        if(left_down){
            if (v->right_menu) {
                auto *dll=s.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
                v->selection_plot=dll->getInterfaceIFace()->getSelectionPlot()==plot;
            }
            v->selectable_city=city && s.get<bool(*)(const CvPlot*,bool,TeamTypes)>("_ZNK6CvPlot6isCityEb9TeamTypes")(plot,false,NO_TEAM)
                && s.get<bool(*)(const CvCity*)>("_ZNK6CvCity13canBeSelectedEv")(city);
            auto *center=s.get<CvUnit*(*)(const CvPlot*)>("_ZNK6CvPlot13getCenterUnitEv")(plot);
            if(center && s.get<PlayerTypes(*)(const CvUnit*)>("_ZNK6CvUnit8getOwnerEv")(center)==active)v->center=center;
        }
    });
}
extern "C" int x5_pointer_focus(void* mod,void* base,int* out,x5_failure* f) {
    return x5world::run(mod,base,f,[&](const x5world::Session &s) {
        auto *dll=s.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
        *out=dll->getInterfaceIFace()->isFocused();
    });
}
extern "C" int x5_pointer_city_plot(void* mod,void* base,int op,void* selected,void* plot,int alt,int shift,int ctrl,x5_failure* failure) {
    return x5world::run(mod,base,failure,[&](const x5world::Session &s){
        const char* method = nullptr;
        switch(op) {
        case X5_CITY_PLOT_LEFT: method="_ZNK6CvGame26handleCityScreenPlotPickedEP6CvCityP6CvPlotbbb"; break;
        case X5_CITY_PLOT_DOUBLE: method="_ZNK6CvGame32handleCityScreenPlotDoublePickedEP6CvCityP6CvPlotbbb"; break;
        case X5_CITY_PLOT_RIGHT: method="_ZNK6CvGame31handleCityScreenPlotRightPickedEP6CvCityP6CvPlotbbb"; break;
        case X5_CITY_RALLY: method="_ZNK6CvGame25handleCityPlotRightPickedEP6CvCityP6CvPlotbbb"; break;
        default: throw std::runtime_error("unknown city plot gesture");
        }
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        s.get<void(*)(const CvGame*,CvCity*,CvPlot*,bool,bool,bool)>(method)(&game,static_cast<CvCity*>(selected),static_cast<CvPlot*>(plot),alt,shift,ctrl);
    });
}
extern "C" int x5_pointer_select(void *mod,void *base,void *unit,int ctrl,int alt,x5_failure *f){
    return x5world::run(mod,base,f,[&](const x5world::Session &s){
        auto *dll=s.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
        dll->getInterfaceIFace()->selectGroup(static_cast<CvUnit*>(unit),false,ctrl,alt);
    });
}
extern "C" int x5_pointer_look(uintptr_t token,void *mod,void *base,float x,float y,float z,x5_failure *f){
    return x5world::run(mod,base,f,[&](const x5world::Session&){
        x5_look_at_point(token,mod,base,NiPoint3(x,y,z),false);
    });
}
extern "C" int x5_pointer_cancel(void *mod,void *base,x5_failure *f){
    return x5world::run(mod,base,f,[&](const x5world::Session &s){
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        s.get<void(*)(const CvGame*,int,int,int,int,int,bool,bool)>("_ZNK6CvGame27selectionListGameNetMessageEiiiiibb")(&game,GAMEMESSAGE_DO_COMMAND,COMMAND_CANCEL_ALL,-1,-1,0,false,false);
    });
}

extern "C" int x5_pointer_flag(void *mod,void *base,void *plot,x5_failure *f) {
    return x5world::run(mod,base,f,[&](const x5world::Session &s) {
        s.get<void(*)(CvPlot*)>("_ZN6CvPlot16updateFlagSymbolEv")(static_cast<CvPlot*>(plot));
    });
}
extern "C" int x5_pointer_report_goto(void *mod,void *base,void *plot,x5_failure *f) {
    return x5world::run(mod,base,f,[&](const x5world::Session &s) {
        auto &g=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto p=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&g);
        auto &r=s.get<CvEventReporter&(*)()>("_ZN15CvEventReporter11getInstanceEv")();
        s.get<void(*)(CvEventReporter*,CvPlot*,PlayerTypes)>("_ZN15CvEventReporter11gotoPlotSetEP6CvPlot11PlayerTypes")(&r,static_cast<CvPlot*>(plot),p);
    });
}
extern "C" int x5_path_marker(void *mod,void *base,int x,int y,void **out,x5_failure *f) {
    return x5world::run(mod,base,f,[&](const x5world::Session &s) {
        auto &map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
        *out=s.get<CvPlot*(*)(const CvMap*,int,int)>("_ZNK5CvMap4plotEii")(&map,x,y);
        if(!*out)throw std::runtime_error("native waypoint outside lattice");
    });
}
extern "C" int x5_pointer_path(void *mod,void *base,void *group,void *target,x5_interface_path *v,x5_failure *f) {
    return x5world::run(mod,base,f,[&](const x5world::Session &s) {
        auto *selected=static_cast<CvSelectionGroup*>(group);
        auto *unit=s.get<CvUnit*(*)(const CvSelectionGroup*)>("_ZNK16CvSelectionGroup11getHeadUnitEv")(selected);
        if(!unit)return;
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto team=s.get<TeamTypes(*)(const CvGame*)>("_ZNK6CvGame13getActiveTeamEv")(&game);
        if(team!=s.get<TeamTypes(*)(const CvUnit*)>("_ZNK6CvUnit7getTeamEv")(unit))return;
        auto *dll=s.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
        auto &finder=s.get<FAStar&(*)(CvGlobals*)>("_ZN9CvGlobals22getInterfacePathFinderEv")(s.gc);
        auto *api=dll->getFAStarIFace();


        auto *orders = target ? selected
                              : s.get<CvSelectionGroup *(*)(const CvUnit *)>(
                                    "_ZNK6CvUnit8getGroupEv")(unit);
        if (!orders)
          return;
        api->SetData(&finder, orders);
        const bool air =
            s.get<DomainTypes (*)(const CvUnit *)>(
                "_ZNK6CvUnit13getDomainTypeEv")(unit) == DOMAIN_AIR;
        const auto xy = s.plots();
        const auto unitXY = s.units();
        int sx = unitXY.x(unit), sy = unitXY.y(unit);
        auto &map =
            s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
        int count =
            s.get<int (*)(const CvMap *)>("_ZNK5CvMap8numPlotsEv")(&map);
        if (count < 1)
          throw std::runtime_error("empty map during interface path");
        std::vector<x5_waypoint> rows;
        auto append = [&](CvPlot *to, bool numbered) {
          if (!to)
            return;
          const int tx = xy.x(to), ty = xy.y(to);
          if (!air && api->GeneratePath(&finder, sx, sy, tx, ty, false,
                                        MOVE_DECLARE_WAR, true)) {
            auto begin = rows.size();
            for (auto *n = api->GetLastNode(&finder); n; n = n->m_pParent) {
              if (rows.size() - begin >= size_t(count))
                throw std::runtime_error("cyclic interface path");
              rows.push_back(
                  {n->m_iX, n->m_iY, n->m_iData2, 0, numbered, 0, 1});
            }
            if (rows.size() == begin || rows.back().x != sx ||
                rows.back().y != sy || rows[begin].x != tx ||
                rows[begin].y != ty)
              throw std::runtime_error(
                  "interface path endpoints differ from the active mission");
            std::reverse(rows.begin() + begin, rows.end());
            rows[begin].start = 1;
            if (numbered && s.get<bool (*)(const CvPlot *, bool)>(
                                "_ZNK6CvPlot15isActiveVisibleEb")(to, true)) {
              auto active = s.get<PlayerTypes (*)(const CvGame *)>(
                  "_ZNK6CvGame15getActivePlayerEv")(&game);
              rows.back().hostile =
                  s.get<bool (*)(const CvPlot *, PlayerTypes)>(
                      "_ZNK6CvPlot18isVisibleEnemyUnitE11PlayerTypes")(to,
                                                                       active);
            }
          } else {

            bool valid =
                air && s.get<bool (*)(CvSelectionGroup *, CvPlot *, bool)>(
                           "_ZN16CvSelectionGroup11canMoveIntoEP6CvPlotb")(
                           selected, to, false);
            rows.push_back({tx, ty, 0, 1, 0, 0, valid});
          }
          sx = tx;
          sy = ty;
        };
        if (target)
          append(static_cast<CvPlot *>(target), true);
        else {
          using Node = CLLNode<MissionData>;
          auto *node = s.get<Node *(*)(const CvSelectionGroup *)>(
              "_ZNK16CvSelectionGroup20headMissionQueueNodeEv")(orders);
          auto next = s.get<Node *(*)(const CvSelectionGroup *, Node *)>(
              "_ZNK16CvSelectionGroup20nextMissionQueueNodeEP7CLLNodeI11Mission"
              "DataE");
          auto plot =
              s.get<CvPlot *(*)(const CvMap *, int, int)>("_ZNK5CvMap4plotEii");
          auto info = s.get<CvMissionInfo &(*)(CvGlobals *, MissionTypes)>(
              "_ZN9CvGlobals14getMissionInfoE12MissionTypes");
          auto targets = s.get<bool (*)(const CvMissionInfo *)>(
              "_ZNK13CvMissionInfo8isTargetEv");
          bool first = true;
          for (; node; node = next(orders, node)) {
            const auto &m = node->m_data;
            if (!targets(&info(s.gc, m.eMissionType)))
              continue;
            append(plot(&map, m.iData1, m.iData2),
                   first && m.eMissionType != MISSION_ROUTE_TO);
            first = false;
          }
        }
        if (rows.empty())
          return;
        auto *out = static_cast<x5_waypoint *>(
            std::calloc(rows.size(), sizeof(x5_waypoint)));
        if(!out)throw std::bad_alloc();
        std::copy(rows.begin(),rows.end(),out);
        v->path=out;v->count=rows.size();
    });
}

static_assert(INTERFACEMODE_SELECTION==0 && INTERFACEMODE_GLOBELAYER_INPUT==4);
extern "C" int x5_mode_info(void* mod,void* base,int requested,int* tracks,int* mission,x5_failure* f){
    return x5world::run(mod,base,f,[&](const x5world::Session& s){
        auto &rows=s.infos<CvInterfaceModeInfo>("_ZN9CvGlobals20getInterfaceModeInfoEv");
        if(requested<0 || size_t(requested)>=rows.size() || !rows[requested])
            throw std::runtime_error("interface mode outside the active SDK catalog");
        *tracks=s.get<bool(*)(const CvInterfaceModeInfo*)>("_ZNK19CvInterfaceModeInfo11getGotoPlotEv")(rows[requested]);
        *mission=s.get<int(*)(const CvInterfaceModeInfo*)>("_ZNK19CvInterfaceModeInfo14getMissionTypeEv")(rows[requested]);
    });
}
extern "C" int x5_mode_pick(uintptr_t token,void* mod,void* base,int x,int y,void** result,x5_failure* f){
    return x5world::run(mod,base,f,[&](const x5world::Session&){
        NiPoint3 pt{};*result=x5_ground_pick(token,mod,base,x,y,pt);
    });
}
extern "C" int x5_mode_allows(void* mod,void* base,void* group,int mode,void* plot,int* allowed,x5_failure* f){
    return x5world::run(mod,base,f,[&](const x5world::Session& s){
        *allowed=group && plot && s.get<bool(*)(CvSelectionGroup*,InterfaceModeTypes,CvPlot*)>("_ZN16CvSelectionGroup20canDoInterfaceModeAtE18InterfaceModeTypesP6CvPlot")(
            static_cast<CvSelectionGroup*>(group),InterfaceModeTypes(mode),static_cast<CvPlot*>(plot));
    });
}
extern "C" int x5_mode_send(void* mod,void* base,int mission,int x,int y,int shift,x5_failure* f){
    return x5world::run(mod,base,f,[&](const x5world::Session& s){
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        s.get<void(*)(const CvGame*,int,int,int,int,int,bool,bool)>("_ZNK6CvGame27selectionListGameNetMessageEiiiiibb")(
            &game,GAMEMESSAGE_PUSH_MISSION,mission,x,y,0,false,shift!=0);
    });
}
extern "C" int x5_plot_xy(void* mod,void* base,void* raw,int32_t* x,int32_t* y,x5_failure* f){
    return x5world::run(mod,base,f,[&](const x5world::Session& s){
        const auto xy = s.plots();
        auto *p=static_cast<CvPlot*>(raw);*x=p?xy.x(p):-1;*y=p?xy.y(p):-1;
    });
}

extern "C" int x5_active_plot_revealed_v1(void *mod, void *base, void *plot,
                                          int *out, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto &game =
        s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    auto team = s.get<TeamTypes (*)(const CvGame *)>(
        "_ZNK6CvGame13getActiveTeamEv")(&game);
    *out = s.get<bool (*)(const CvPlot *, TeamTypes, bool)>(
        "_ZNK6CvPlot10isRevealedE9TeamTypesb")(static_cast<CvPlot *>(plot),
                                               team, false);
  });
}
