//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "unit_sub_queries.h"
#include "CvArtFileMgr.h"
#include "CvPlayerAI.h"
#include "CvRandom.h"
#include "CvGameAI.h"
#include "CvPlot.h"
#include "CvMap.h"
#include "footstep.hpp"
#include "CvSelectionGroup.h"
#include "CvUnit.h"
#include <memory>

namespace {
CvUnit *checkedUnit(const x5world::Session &s,x5_unit_query_owner owner) {
 if(owner.player<0 || owner.player>=s.playerCount() || owner.unit<0 || !owner.sdk)
  throw std::runtime_error("UnitSub query has no full SDK identity");
 auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(owner.player));
 auto *unit=s.get<CvUnit*(*)(const CvPlayer*,int)>("_ZNK8CvPlayer7getUnitEi")(&player,owner.unit);
 if(!unit || reinterpret_cast<uintptr_t>(unit)!=owner.sdk)
  throw std::runtime_error("UnitSub query reached a stale SDK allocation");
 return unit;
}
PlayerTypes visualOwner(const x5world::Session &s,const CvUnit *unit) {
 const auto visual=s.get<PlayerTypes(*)(const CvUnit*,TeamTypes)>("_ZNK6CvUnit14getVisualOwnerE9TeamTypes")(unit,NO_TEAM);
 if(visual<0 || visual>=s.playerCount())throw std::runtime_error("Unit visual owner outside current SDK roster");
 return visual;
}
CvAnimationPathInfo *path(const x5world::Session &s,int32_t id) {
 auto &rows=s.infos<CvAnimationPathInfo>("_ZN9CvGlobals20getAnimationPathInfoEv");
 if(id<0 || size_t(id)>=rows.size() || !rows[id]) throw std::runtime_error("UnitSub animation path outside current SDK catalog");
 return rows[id];
}
CvAnimationCategoryInfo *category(const x5world::Session &s,int32_t id) {
 auto &rows=s.infos<CvAnimationCategoryInfo>("_ZN9CvGlobals24getAnimationCategoryInfoEv");
 if(id<0 || size_t(id)>=rows.size() || !rows[id]) throw std::runtime_error("UnitSub animation category outside current SDK catalog");
 return rows[id];
}


bool missionValue(const x5world::Session &s,int32_t op,int32_t id,x5_unit_query_value *out) {
 switch(op) {
 case X5_UQ_MISSION_EVENT: {
  auto &rows=s.infos<CvMissionInfo>("_ZN9CvGlobals14getMissionInfoEv");
  if(id<0 || size_t(id)>=rows.size() || !rows[id])throw std::runtime_error("Mission outside current SDK catalog");
  out->integer=s.get<EntityEventTypes(*)(const CvMissionInfo*)>("_ZNK13CvMissionInfo14getEntityEventEv")(rows[id]);return true;
 }
 case X5_UQ_EVENT_PATH:case X5_UQ_EVENT_EFFECT: {
  auto &rows=s.infos<CvEntityEventInfo>("_ZN9CvGlobals18getEntityEventInfoEv");
  if(id<0 || size_t(id)>=rows.size() || !rows[id])throw std::runtime_error("Mission event outside current SDK catalog");
  if(op==X5_UQ_EVENT_PATH)out->integer=s.get<AnimationPathTypes(*)(const CvEntityEventInfo*,int)>("_ZNK17CvEntityEventInfo20getAnimationPathTypeEi")(rows[id],0);
  else out->integer=s.get<EffectTypes(*)(const CvEntityEventInfo*,int)>("_ZNK17CvEntityEventInfo13getEffectTypeEi")(rows[id],0);
  return true;
 }
 case X5_UQ_PATH_FIRST_CATEGORY:
  out->integer=s.get<int(*)(CvAnimationPathInfo*,int)>("_ZN19CvAnimationPathInfo15getPathCategoryEi")(path(s,id),0);return true;
 case X5_UQ_CATEGORY_BASE:
  out->integer=s.get<int(*)(CvAnimationCategoryInfo*)>("_ZN23CvAnimationCategoryInfo17getCategoryBaseIDEv")(category(s,id));return true;
 default:return false;
 }
}
void plotPointValue(const x5world::Session &s,uintptr_t pointer,x5_unit_query_value *out) {
 if(!pointer)throw std::runtime_error("Point query lacks its reached physical plot");
 auto point=s.get<NiPoint3(*)(const CvPlot*)>("_ZNK6CvPlot8getPointEv")(reinterpret_cast<const CvPlot*>(pointer));
 out->point[0]=point.x;out->point[1]=point.y;out->point[2]=point.z;
}
struct PathStorage { std::vector<x5_unit_path_entry> entries; };
struct LayerStorage { std::vector<int32_t> entries; };
void pathEntries(const x5world::Session &s,int32_t id,x5_unit_path_entries *out) {
  auto *row=path(s,id);
  auto count=s.get<int(*)(CvAnimationPathInfo*)>("_ZN19CvAnimationPathInfo21getNumPathDefinitionsEv")(row);
  if(count<0)throw std::runtime_error("negative SDK animation path length");
  auto code=s.get<int(*)(CvAnimationPathInfo*,int)>("_ZN19CvAnimationPathInfo15getPathCategoryEi");
  auto parameter=s.get<float(*)(CvAnimationPathInfo*,int)>("_ZN19CvAnimationPathInfo16getPathParameterEi");
  auto data=std::make_unique<PathStorage>();data->entries.reserve(size_t(count));
  for(int i=0;i<count;++i)data->entries.push_back({code(row,i),parameter(row,i)});
  *out={data.get(),data->entries.data(),data->entries.size()};data.release();
}
bool animationValue(const x5world::Session &s,int32_t op,int32_t id,x5_unit_query_value *out) {
 switch(op) {
 case X5_UQ_PATH_MISSION:out->integer=s.get<bool(*)(const CvAnimationPathInfo*)>("_ZNK19CvAnimationPathInfo13isMissionPathEv")(path(s,id));return true;
 case X5_UQ_CATEGORY_BASE:return missionValue(s,op,id,out);
 case X5_UQ_CATEGORY_DEFAULT:out->integer=s.get<int(*)(CvAnimationCategoryInfo*)>("_ZN23CvAnimationCategoryInfo20getCategoryDefaultToEv")(category(s,id));return true;
 case X5_UQ_RANDOM:{
  auto &random=s.get<CvRandom&(*)(CvGlobals*)>("_ZN9CvGlobals12getASyncRandEv")(s.gc);
  out->real=s.get<float(*)(CvRandom*)>("_ZN8CvRandom8getFloatEv")(&random);return true;
 }
 default:return false;
 }
}
}
extern "C" int x5_visual_mission_value_v1(void *mod,void *base,int32_t op,int32_t id,uintptr_t plot,x5_unit_query_value *out,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s) {
  *out={};
  if(op==X5_UQ_PLOT_POINT)plotPointValue(s,plot,out);
  else if(op==X5_UQ_SELECTION_LIMIT)out->integer=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals23getUNIT_MULTISELECT_MAXEv")(s.gc);
  else if(!missionValue(s,op,id,out))throw std::runtime_error("Unimplemented copied mission getter");
 });
}
extern "C" int x5_unit_path_entries_v1(void *mod,void *base,x5_unit_query_owner owner,int32_t id,x5_unit_path_entries *out,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s){
  checkedUnit(s,owner);
  pathEntries(s,id,out);
 });
}

extern "C" int x5_animation_path_entries_v1(void *mod,void *base,int32_t id,x5_unit_path_entries *out,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s){pathEntries(s,id,out);});
}
extern "C" int x5_animation_query_v1(void *mod,void *base,int32_t op,int32_t id,x5_unit_query_value *out,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s){
  *out={};if(!animationValue(s,op,id,out))throw std::runtime_error("unknown global animation getter");
 });
}
extern "C" void x5_unit_path_entries_drop(void *p){delete static_cast<PathStorage*>(p);}
extern "C" int x5_unit_path_ids_v1(void *mod,void *base,x5_unit_query_owner owner,x5_unit_path_ids *out,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s){
  auto *unit=checkedUnit(s,owner);
  std::vector<AnimationPathTypes> paths;
  s.get<void(*)(const CvUnit*,std::vector<AnimationPathTypes>&)>("_ZNK6CvUnit22getLayerAnimationPathsERSt6vectorI18AnimationPathTypesSaIS1_EE")(unit,paths);
  auto data=std::make_unique<LayerStorage>();data->entries.reserve(paths.size());
  for(auto value:paths)data->entries.push_back(int32_t(value));
  *out={data.get(),data->entries.data(),data->entries.size()};data.release();
 });
}
extern "C" void x5_unit_path_ids_drop(void *p){delete static_cast<LayerStorage*>(p);}

static_assert(DIRECTION_SOUTH==4);
static_assert(MISSION_FORTIFY==5 && MISSION_FOUND==22 && MISSION_BUILD==33 && MISSION_IDLE==42 && MISSION_DAMAGE==44 && MISSION_MULTI_SELECT==45 && MISSION_MULTI_DESELECT==46);
extern "C" int x5_unit_identity_v1(void *mod,void *base,uintptr_t sdk,int32_t *owner,int32_t *id,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s){
  if(!sdk)throw std::runtime_error("missing Unit construction identity");
  auto *unit=reinterpret_cast<const CvUnit*>(sdk);
  *owner=s.get<PlayerTypes(*)(const CvUnit*)>("_ZNK6CvUnit8getOwnerEv")(unit);
  *id=s.get<int(*)(const CvUnit*)>("_ZNK6CvUnit5getIDEv")(unit);
  x5_unit_query_owner current{};current.sdk=sdk;current.player=*owner;current.unit=*id;checkedUnit(s,current);
 });
}
extern "C" int x5_unit_plot_at_v1(void *mod,void *base,x5_unit_query_owner owner,int32_t x,int32_t y,uintptr_t *out,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s){
  checkedUnit(s,owner);
  auto &map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
  auto *plot=s.get<CvPlot*(*)(const CvMap*,int,int)>("_ZNK5CvMap4plotEii")(&map,x,y);
  const auto xy=s.plots();
  if(!plot || xy.x(plot)!=x || xy.y(plot)!=y)throw std::runtime_error("Unit destination outside its SDK map");
  *out=reinterpret_cast<uintptr_t>(plot);
 });
}


static_assert(sizeof(int)==sizeof(int32_t) && sizeof(UnitSubEntityTypes)==sizeof(int32_t));
static_assert(UNIT_SUB_ENTITY_NORMAL==0 && UNIT_SUB_ENTITY_SIEGE_TOWER==2);
extern "C" int x5_unit_render_priority_v1(void *mod,void *base,x5_unit_query_owner owner,int32_t kind,int32_t group,int32_t *out,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s){
  auto *unit=checkedUnit(s,owner);
  *out=s.get<int(*)(const CvUnit*,UnitSubEntityTypes,int,int)>("_ZNK6CvUnit17getRenderPriorityE18UnitSubEntityTypesii")(unit,UnitSubEntityTypes(kind),group,10);
 });
}
extern "C" int x5_unit_query_v1(void *mod,void *base,x5_unit_query_owner owner,int32_t op,int32_t id,x5_unit_query_value *out,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s){
  auto *unit=checkedUnit(s,owner);*out={};
  switch(op){
  case X5_UQ_PROMOTION_READY:
   out->integer=s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit16isPromotionReadyEv")(unit);break;
  case X5_UQ_ENEMY_GLOW:{
   auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
   auto team=s.get<TeamTypes(*)(const CvGame*)>("_ZNK6CvGame13getActiveTeamEv")(&game);
   out->integer=s.get<bool(*)(const CvUnit*,TeamTypes)>("_ZNK6CvUnit19shouldShowEnemyGlowE9TeamTypes")(unit,team);break;
  }
  case X5_UQ_PARENT_EFFECT_PATH:{
   const char *name;
   if(id==0x8c)name="EFFECT_PROMOTION_UNIT";
   else if(id==0x90)name="EFFECT_ENEMY_GLOW_UNIT";
   else throw std::runtime_error("invalid Parent overlay slot");
   auto index=s.get<int(*)(const CvGlobals*,const char*,bool)>("_ZNK9CvGlobals20getInfoTypeForStringEPKcb")(s.gc,name,false);
   auto &rows=s.infos<CvEffectInfo>("_ZN9CvGlobals13getEffectInfoEv");
   if(index<0 || size_t(index)>=rows.size() || !rows[index])throw std::runtime_error("Parent overlay EffectInfo outside active SDK catalog");
   out->text=rows[index]->getPath();break;
  }
  case X5_UQ_MAP_WRAP_X:case X5_UQ_MAP_WRAP_Y:case X5_UQ_MAP_WIDTH:case X5_UQ_MAP_HEIGHT:{
   auto &map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
   if(op==X5_UQ_MAP_WRAP_X)out->integer=s.wrapsX(map);
   else if(op==X5_UQ_MAP_WRAP_Y)out->integer=s.wrapsY(map);
   else if(op==X5_UQ_MAP_WIDTH)out->integer=s.get<int(*)(const CvMap*)>("_ZNK5CvMap12getGridWidthEv")(&map);
   else out->integer=s.get<int(*)(const CvMap*)>("_ZNK5CvMap13getGridHeightEv")(&map);
   break;
  }
  case X5_UQ_RUN_LOOP:case X5_UQ_RUN_END:
   if(!owner.art)throw std::runtime_error("Unit run-audio query has no current ArtInfo");
   out->integer=op==X5_UQ_RUN_LOOP?s.get<int(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit18getRunLoopSoundTagEv")(reinterpret_cast<const CvArtInfoUnit*>(owner.art)):s.get<int(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit17getRunEndSoundTagEv")(reinterpret_cast<const CvArtInfoUnit*>(owner.art));break;


  case X5_UQ_TRAIL_WIDTH:case X5_UQ_TRAIL_TAPER:case X5_UQ_TRAIL_LENGTH:
  case X5_UQ_TRAIL_FADE_START:case X5_UQ_TRAIL_FADE_FALLOFF:case X5_UQ_TRAIL_TEXTURE:{
   if(!owner.art)throw std::runtime_error("Unit trail query has no retained ArtInfo identity");
   auto *art=reinterpret_cast<const CvArtInfoUnit*>(owner.art);
   switch(op){
   case X5_UQ_TRAIL_WIDTH:out->real=s.get<float(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit13getTrailWidthEv")(art);break;
   case X5_UQ_TRAIL_TAPER:out->real=s.get<float(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit13getTrailTaperEv")(art);break;
   case X5_UQ_TRAIL_LENGTH:out->real=s.get<float(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit14getTrailLengthEv")(art);break;
   case X5_UQ_TRAIL_FADE_START:out->real=s.get<float(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit20getTrailFadeStarTimeEv")(art);break;
   case X5_UQ_TRAIL_FADE_FALLOFF:out->real=s.get<float(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit19getTrailFadeFalloffEv")(art);break;
   case X5_UQ_TRAIL_TEXTURE:out->text=s.get<const char*(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit15getTrailTextureEv")(art);break;
   }
   break;
  }
  case X5_UQ_FLAG:
   if(!owner.plot)throw std::runtime_error("Unit selected Flag query has no reached plot");
   out->entity=s.get<CvFlagEntity*(*)(const CvPlot*)>("_ZNK6CvPlot13getFlagSymbolEv")(reinterpret_cast<const CvPlot*>(owner.plot));break;
  case X5_UQ_GROUP_DEFS:out->integer=s.get<int(*)(const CvUnit*)>("_ZNK6CvUnit19getGroupDefinitionsEv")(unit);break;
  case X5_UQ_GROUP_REQUIRED:out->integer=s.get<int(*)(const CvUnit*,int)>("_ZNK6CvUnit20getUnitGroupRequiredEi")(unit,id);break;
  case X5_UQ_WAITING:out->integer=s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit9isWaitingEv")(unit);break;
  case X5_UQ_BUILD_TYPE:out->integer=s.get<BuildTypes(*)(const CvUnit*)>("_ZNK6CvUnit12getBuildTypeEv")(unit);break;
  case X5_UQ_BUILD_MISSION:case X5_UQ_BUILD_EVENT:{
   auto &rows=s.infos<CvBuildInfo>("_ZN9CvGlobals12getBuildInfoEv");
   if(id<0 || size_t(id)>=rows.size() || !rows[id])throw std::runtime_error("Unit current build outside SDK catalog");
   out->integer=op==X5_UQ_BUILD_MISSION?s.get<int(*)(const CvBuildInfo*)>("_ZNK11CvBuildInfo14getMissionTypeEv")(rows[id]):s.get<int(*)(const CvBuildInfo*)>("_ZNK11CvBuildInfo14getEntityEventEv")(rows[id]);break;
  }
  case X5_UQ_GROUP_POINTER:out->pointer=reinterpret_cast<uintptr_t>(s.get<CvSelectionGroup*(*)(const CvUnit*)>("_ZNK6CvUnit8getGroupEv")(unit));break;
  case X5_UQ_GROUP_INDEX:
   if(!owner.group)throw std::runtime_error("Unit move lacks its reached group");
   out->integer=s.get<int(*)(const CvSelectionGroup*,CvUnit*,int)>("_ZNK16CvSelectionGroup12getUnitIndexEP6CvUniti")(reinterpret_cast<const CvSelectionGroup*>(owner.group),unit,id);break;
  case X5_UQ_SELECTION_COUNT:
   if(!owner.selection)throw std::runtime_error("Unit formation lacks actual interface selection list");
   out->integer=s.get<int(*)(const CvSelectionGroup*)>("_ZNK16CvSelectionGroup11getNumUnitsEv")(reinterpret_cast<const CvSelectionGroup*>(owner.selection));break;
  case X5_UQ_PLOT_POINTER:out->pointer=reinterpret_cast<uintptr_t>(s.get<CvPlot*(*)(const CvUnit*)>("_ZNK6CvUnit4plotEv")(unit));break;
  case X5_UQ_PLOT_COORDS:{if(!owner.plot)throw std::runtime_error("Unit lacks actual plot coordinates");auto *plot=reinterpret_cast<const CvPlot*>(owner.plot);const auto xy=s.plots();out->coords[0]=xy.x(plot);out->coords[1]=xy.y(plot);break;}
  case X5_UQ_PLOT_POINT_X:case X5_UQ_PLOT_POINT_Y:case X5_UQ_PLOT_POINT:{
   if(!owner.plot)throw std::runtime_error("Unit point query lacks its reached plot");
   auto *plot=reinterpret_cast<const CvPlot*>(owner.plot);
   if(op==X5_UQ_PLOT_POINT_X)out->real=s.get<float(*)(const CvPlot*)>("_ZNK6CvPlot9getPointXEv")(plot);
   else if(op==X5_UQ_PLOT_POINT_Y)out->real=s.get<float(*)(const CvPlot*)>("_ZNK6CvPlot9getPointYEv")(plot);
   else plotPointValue(s,owner.plot,out);break;
  }
  case X5_UQ_PLOT_SIZE:out->real=s.get<float(*)(CvGlobals*)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc);break;
  case X5_UQ_FACING:out->integer=s.get<DirectionTypes(*)(const CvUnit*,bool)>("_ZNK6CvUnit18getFacingDirectionEb")(unit,false);break;
  case X5_UQ_DIRECTION_ANGLE:out->real=s.get<float(*)(DirectionTypes)>("_Z14directionAngle14DirectionTypes")(DirectionTypes(id));break;
  case X5_UQ_SPACING:out->real=s.get<float(*)(CvGlobals*)>("_ZN9CvGlobals28getUNIT_MULTISELECT_DISTANCEEv")(s.gc);break;
  case X5_UQ_FORMATION_TYPE:out->text=s.get<const char*(*)(const CvUnit*)>("_ZNK6CvUnit16getFormationTypeEv")(unit);break;
  case X5_UQ_SPEED:out->real=s.get<float(*)(const CvUnit*)>("_ZNK6CvUnit20getAnimationMaxSpeedEv")(unit);break;
  case X5_UQ_PAD:out->real=s.get<float(*)(const CvUnit*)>("_ZNK6CvUnit19getAnimationPadTimeEv")(unit);break;
  case X5_UQ_QUICK:{
   auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
   auto player=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
   if(s.get<bool(*)(const CvGame*)>("_ZNK6CvGame20isNetworkMultiPlayerEv")(&game))player=PlayerTypes(owner.player);
   if(player<0 || player>=s.playerCount())throw std::runtime_error("Unit ExecuteMove option player unavailable");
   auto &actual=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(player);
   out->integer=s.get<bool(*)(const CvPlayer*,PlayerOptionTypes)>("_ZNK8CvPlayer8isOptionE17PlayerOptionTypes")(&actual,PLAYEROPTION_QUICK_MOVES);break;
  }
  case X5_UQ_PATH_MISSION:case X5_UQ_CATEGORY_BASE:case X5_UQ_CATEGORY_DEFAULT:case X5_UQ_RANDOM:
   animationValue(s,op,id,out);break;
  case X5_UQ_RANGED:out->integer=s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit8isRangedEv")(unit);break;
  case X5_UQ_DAMAGE_STATES:
   if(!owner.art)throw std::runtime_error("UnitSub damage query has no retained ArtInfo");
   out->integer=s.get<int(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit15getDamageStatesEv")(reinterpret_cast<const CvArtInfoUnit*>(owner.art));break;
  case X5_UQ_DAMAGE:out->integer=s.get<int(*)(const CvUnit*)>("_ZNK6CvUnit9getDamageEv")(unit);break;
  case X5_UQ_MAX_HP:out->integer=s.get<int(*)(const CvUnit*)>("_ZNK6CvUnit12maxHitPointsEv")(unit);break;
  case X5_UQ_PAGE_MAX:out->integer=s.get<int(*)(const CvGlobals*,const char*)>("_ZNK9CvGlobals12getDefineINTEPKc")(s.gc,"UNIT_ANIM_PAGE_MAX");break;
  case X5_UQ_MISSION_EVENT:case X5_UQ_EVENT_PATH:case X5_UQ_EVENT_EFFECT:case X5_UQ_PATH_FIRST_CATEGORY:
   missionValue(s,op,id,out);break;
  case X5_UQ_PLOT_VISIBLE:{auto *plot=s.get<CvPlot*(*)(const CvUnit*)>("_ZNK6CvUnit4plotEv")(unit);out->integer=plot&&s.get<bool(*)(const CvPlot*,bool)>("_ZNK6CvPlot15isActiveVisibleEb")(plot,true);break;}
  case X5_UQ_INVISIBLE:{auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);auto team=s.get<TeamTypes(*)(const CvGame*)>("_ZNK6CvGame13getActiveTeamEv")(&game);out->integer=s.get<bool(*)(const CvUnit*,TeamTypes,bool,bool)>("_ZNK6CvUnit11isInvisibleE9TeamTypesbb")(unit,team,true,true);break;}
  case X5_UQ_CENTER:{auto *plot=s.get<CvPlot*(*)(const CvUnit*)>("_ZNK6CvUnit4plotEv")(unit);out->integer=plot&&s.get<CvUnit*(*)(const CvPlot*)>("_ZNK6CvPlot18getDebugCenterUnitEv")(plot)==unit;break;}
  case X5_UQ_PLOT_FIGHT:{auto *plot=s.get<CvPlot*(*)(const CvUnit*)>("_ZNK6CvUnit4plotEv")(unit);out->integer=plot&&s.get<bool(*)(const CvPlot*)>("_ZNK6CvPlot10isFightingEv")(plot);break;}
  case X5_UQ_SELECTION_LIMIT:out->integer=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals23getUNIT_MULTISELECT_MAXEv")(s.gc);break;
  case X5_UQ_SELECTION_INDEX:if(!owner.selection)throw std::runtime_error("Unit visibility lacks current selection group");out->integer=s.get<int(*)(const CvSelectionGroup*,CvUnit*,int)>("_ZNK16CvSelectionGroup12getUnitIndexEP6CvUniti")(reinterpret_cast<const CvSelectionGroup*>(owner.selection),unit,id);break;
  case X5_UQ_FIGHT:out->integer=s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit10isFightingEv")(unit);break;
  case X5_UQ_RENDER_ALWAYS:out->integer=s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit14isRenderAlwaysEv")(unit);break;
  case X5_UQ_ATTACKING:out->integer=s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit11isAttackingEv")(unit);break;
  case X5_UQ_SUICIDE:out->integer=s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit9isSuicideEv")(unit);break;
  case X5_UQ_PLOT_BEST_DEFENDER:{
   if(!owner.plot)throw std::runtime_error("Air reaction lacks its SDK plot");
   const auto player=s.get<PlayerTypes(*)(const CvUnit*)>("_ZNK6CvUnit8getOwnerEv")(unit);
   using Best=CvUnit*(*)(const CvPlot*,PlayerTypes,PlayerTypes,const CvUnit*,bool,bool,bool);
   const auto best=s.get<Best>("_ZNK6CvPlot15getBestDefenderE11PlayerTypesS0_PK6CvUnitbbb");
   auto *other=best(reinterpret_cast<const CvPlot*>(owner.plot),NO_PLAYER,player,nullptr,false,false,false);
   out->pointer=reinterpret_cast<uintptr_t>(other);
   out->entity=other?other->getEntity():nullptr;break;
  }
  case X5_UQ_COMBAT_UNIT:{
   auto *other=s.get<CvUnit*(*)(const CvUnit*)>("_ZNK6CvUnit13getCombatUnitEv")(unit);
   out->integer=other!=nullptr;out->pointer=reinterpret_cast<uintptr_t>(other);
   out->entity=other?other->getEntity():nullptr;break;
  }
  case X5_UQ_DEAD:out->integer=s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit6isDeadEv")(unit);break;


  case X5_UQ_PATROL_SOUND:{
   const auto visual=visualOwner(s,unit);
   auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(visual);
   const auto era=s.get<EraTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer13getCurrentEraEv")(&player);
   const auto &eras=s.infos<CvEraInfo>("_ZN9CvGlobals10getEraInfoEv");
   if(era<0 || size_t(era)>=eras.size() || !eras[era])throw std::runtime_error("Patrol era outside current SDK catalog");
   if(s.get<int(*)(const CvUnit*)>("_ZNK6CvUnit19getGroupDefinitionsEv")(unit)<1)
    throw std::runtime_error("Patrol unit has no first art group");
   auto *art=s.get<const CvArtInfoUnit*(*)(const CvUnit*,int,EraTypes)>("_ZNK6CvUnit10getArtInfoEi8EraTypes")(unit,0,era);
   if(!art)throw std::runtime_error("Patrol unit has no selected ArtInfo");
   out->integer=s.get<int(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit17getPatrolSoundTagEv")(art);
   break;
  }

  case X5_UQ_VISUAL_TEAM:{
   const auto visual=visualOwner(s,unit);
   auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(visual);
   out->integer=s.get<TeamTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer7getTeamEv")(&player);
   break;
  }
  case X5_UQ_ART_SHADOW_ATTACH_NODE:{
   if(!owner.art)throw std::runtime_error("Projectile target lacks its retained physical ArtInfo");
   out->text=s.get<const char*(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit19getShadowAttachNodeEv")(reinterpret_cast<const CvArtInfoUnit*>(owner.art));
   break;
  }
  case X5_UQ_ART_RANGED:case X5_UQ_COMBAT_EXEMPT:case X5_UQ_EXCHANGE_ANGLE:{
   if(!owner.art)throw std::runtime_error("Battle descriptor lacks its retained physical ArtInfo");
   auto *art=reinterpret_cast<const CvArtInfoUnit*>(owner.art);
   if(op==X5_UQ_ART_RANGED)out->integer=s.get<bool(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit14getActAsRangedEv")(art);
   else if(op==X5_UQ_COMBAT_EXEMPT)out->integer=s.get<bool(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit15getCombatExemptEv")(art);
   else out->real=s.get<float(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit16getExchangeAngleEv")(art);
   break;
  }
  case X5_UQ_COMBAT_TIMER:out->integer=s.get<int(*)(const CvUnit*)>("_ZNK6CvUnit14getCombatTimerEv")(unit);break;
  case X5_UQ_SUB_ALIVE:out->integer=s.get<int(*)(const CvUnit*)>("_ZNK6CvUnit16getSubUnitsAliveEv")(unit);break;
  case X5_UQ_GROUP_SIZE:out->integer=s.get<int(*)(const CvUnit*)>("_ZNK6CvUnit12getGroupSizeEv")(unit);break;
  case X5_UQ_CARDINAL:out->integer=s.get<bool(*)(DirectionTypes)>("_Z19isCardinalDirection14DirectionTypes")(static_cast<DirectionTypes>(id));break;
  case X5_UQ_CAN_FIGHT:out->integer=s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit8canFightEv")(unit);break;
  case X5_UQ_BATTLE_DISTANCE:case X5_UQ_RANGED_DEATH_TIME:
   if(!owner.art)throw std::runtime_error("Battle query has no retained ArtInfo identity");
   out->real=op==X5_UQ_BATTLE_DISTANCE?s.get<float(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit17getBattleDistanceEv")(reinterpret_cast<const CvArtInfoUnit*>(owner.art)):s.get<float(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit18getRangedDeathTimeEv")(reinterpret_cast<const CvArtInfoUnit*>(owner.art));break;
  case X5_UQ_PLOT_X:case X5_UQ_PLOT_Y:{
   if(!owner.plot)throw std::runtime_error("Battle direction reached a null plot");
   const auto xy=s.plots();auto *plot=reinterpret_cast<const CvPlot*>(owner.plot);
   out->integer=op==X5_UQ_PLOT_X?xy.x(plot):xy.y(plot);break;
  }
  case X5_UQ_BELOW_WATER:out->integer=s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit18isRenderBelowWaterEv")(unit);break;
  case X5_UQ_DOMAIN:out->integer=s.get<DomainTypes(*)(const CvUnit*)>("_ZNK6CvUnit13getDomainTypeEv")(unit);break;
  case X5_UQ_FOOTSTEP_COUNT:out->integer=s.get<int&(*)(CvGlobals*)>("_ZN9CvGlobals24getNumFootstepAudioTypesEv")(s.gc);break;
  default:throw std::runtime_error("unknown UnitSub scalar query");
  }
 });
}
extern "C" int x5_unit_sub_art_v1(void *mod,void *base,x5_unit_query_owner owner,int32_t group,x5_unit_sub_art *out,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s){
  auto *unit=checkedUnit(s,owner);
  const auto count=s.get<int(*)(const CvUnit*)>("_ZNK6CvUnit19getGroupDefinitionsEv")(unit);
  if(group<0 || group>=count)throw std::runtime_error("UnitSub group outside current ArtInfo source");
  auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(owner.player));
  const auto era=s.get<EraTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer13getCurrentEraEv")(&player);
  auto *art=s.get<const CvArtInfoUnit*(*)(const CvUnit*,int,EraTypes)>("_ZNK6CvUnit10getArtInfoEi8EraTypes")(unit,group,era);
  if(!art)throw std::runtime_error("UnitSub has no actual selected ArtInfo");
  *out={};out->art=reinterpret_cast<uintptr_t>(art);
  out->nif=s.get<const char*(*)(const CvArtInfoAsset*)>("_ZNK14CvArtInfoAsset6getNIFEv")(art);
  out->shader=s.get<const char*(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit12getShaderNIFEv")(art);
  out->kfm=s.get<const char*(*)(const CvArtInfoAsset*)>("_ZNK14CvArtInfoAsset6getKFMEv")(art);
  out->tag=s.get<const char*(*)(const CvAssetInfoBase*)>("_ZNK15CvAssetInfoBase6getTagEv")(art);
  out->shadow=s.get<const char*(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit12getShadowNIFEv")(art);
  out->shadow_node=s.get<const char*(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit19getShadowAttachNodeEv")(art);
  out->trail=s.get<const char*(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit15getTrailTextureEv")(art);
  out->scale=s.get<float(*)(const CvScalableInfo*)>("_ZNK14CvScalableInfo8getScaleEv")(art);
  out->shadow_scale=s.get<float(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit14getShadowScaleEv")(art);
  out->trail_width=s.get<float(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit13getTrailWidthEv")(art);
  out->bank_rate=s.get<float(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit11getBankRateEv")(art);
  out->domain=s.get<DomainTypes(*)(const CvUnit*)>("_ZNK6CvUnit13getDomainTypeEv")(unit);
  out->mech=s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit10isMechUnitEv")(unit);
  out->leader=s.get<const UnitTypes(*)(const CvUnit*)>("_ZNK6CvUnit17getLeaderUnitTypeEv")(unit);
  out->act_as_land=s.get<bool(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit12getActAsLandEv")(art);
  out->act_as_air=s.get<bool(*)(const CvArtInfoUnit*)>("_ZNK13CvArtInfoUnit11getActAsAirEv")(art);
 });
}



extern "C" int x5_unit_visual_v1(void *mod,void *base,x5_unit_query_owner owner,x5_unit_visual *out,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s){
  auto *unit=checkedUnit(s,owner);
  *out={};
  const auto visual=visualOwner(s,unit);
  auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(visual);
  const auto palette=s.get<PlayerColorTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer14getPlayerColorEv")(&player);
  const auto &rows=s.infos<CvPlayerColorInfo>("_ZN9CvGlobals18getPlayerColorInfoEv");
  if(palette<0 || size_t(palette)>=rows.size() || !rows[palette])throw std::runtime_error("Unit visual palette outside current SDK catalog");
  out->visual_owner=visual;out->player_color=palette;
  out->primary=s.get<ColorTypes(*)(const CvPlayerColorInfo*)>("_ZNK17CvPlayerColorInfo19getColorTypePrimaryEv")(rows[palette]);
  out->secondary=s.get<ColorTypes(*)(const CvPlayerColorInfo*)>("_ZNK17CvPlayerColorInfo21getColorTypeSecondaryEv")(rows[palette]);

  const auto &colors=s.infos<CvColorInfo>("_ZN9CvGlobals12getColorInfoEv");
  const auto color=s.get<const NiColorA&(*)(const CvColorInfo*)>("_ZNK11CvColorInfo8getColorEv");
  const auto copy=[&](int id,float *dst){
   if(id<0 || size_t(id)>=colors.size() || !colors[id])throw std::runtime_error("Unit visual color outside current SDK catalog");
   const auto &c=color(colors[id]);dst[0]=c.r;dst[1]=c.g;dst[2]=c.b;dst[3]=c.a;
  };
  copy(out->primary,out->primary_rgba);copy(out->secondary,out->secondary_rgba);
  auto decal=std::make_unique<CvWString>(s.get<CvWString(*)(const CvPlayer*)>("_ZNK8CvPlayer12getFlagDecalEv")(&player));
  out->decal=reinterpret_cast<const x5_wide*>(decal->c_str());out->decal_length=decal->size();out->storage=decal.release();
 });
}
extern "C" void x5_unit_visual_drop(void *storage){delete static_cast<CvWString*>(storage);}
extern "C" int x5_unit_footstep_name_v1(void *mod,void *base,x5_unit_query_owner owner,int32_t id,const char **out,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s){
  checkedUnit(s,owner);
  const auto count=s.get<int&(*)(CvGlobals*)>("_ZN9CvGlobals24getNumFootstepAudioTypesEv")(s.gc);
  if(id<0||id>=count)throw std::runtime_error("Unit footstep index outside current SDK catalog");
  *out=s.get<CvString&(*)(CvGlobals*,int)>("_ZN9CvGlobals20getFootstepAudioTagsEi")(s.gc,id).c_str();
 });
}
extern "C" int x5_unit_footstep_script_v2(void *mod,void *base,x5_unit_query_owner owner,float x,float y,int32_t tag,x5_footstep_result *out,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s){
  checkedUnit(s,owner);
  *out=x5world::readFootstep(s,x,y,tag);
 });
}



extern "C" int x5_unit_primary_v1(void *mod,void *base,x5_unit_query_owner owner,x5_unit_visual *out,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s){
  auto *unit=checkedUnit(s,owner);*out={};
  const auto visual=visualOwner(s,unit);
  auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(visual);
  const auto palette=s.get<PlayerColorTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer14getPlayerColorEv")(&player);
  const auto &rows=s.infos<CvPlayerColorInfo>("_ZN9CvGlobals18getPlayerColorInfoEv");
  if(palette<0 || size_t(palette)>=rows.size() || !rows[palette])throw std::runtime_error("Unit BODY palette outside current SDK catalog");
  const auto primary=s.get<ColorTypes(*)(const CvPlayerColorInfo*)>("_ZNK17CvPlayerColorInfo19getColorTypePrimaryEv")(rows[palette]);
  const auto &colors=s.infos<CvColorInfo>("_ZN9CvGlobals12getColorInfoEv");
  if(primary<0 || size_t(primary)>=colors.size() || !colors[primary])throw std::runtime_error("Unit BODY primary outside current SDK catalog");
  const auto &c=s.get<const NiColorA&(*)(const CvColorInfo*)>("_ZNK11CvColorInfo8getColorEv")(colors[primary]);
  out->visual_owner=visual;out->player_color=palette;out->primary=primary;
  out->primary_rgba[0]=c.r;out->primary_rgba[1]=c.g;out->primary_rgba[2]=c.b;out->primary_rgba[3]=c.a;
 });
}



extern "C" int x5_unit_direction_v1(void *mod,void *base,x5_unit_query_owner owner,uintptr_t other,int32_t *out,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s){
  checkedUnit(s,owner);
  if(!owner.plot || !other)throw std::runtime_error("Battle direction reached a null source plot");
  *out=s.get<DirectionTypes(*)(const CvPlot*,const CvPlot*)>("_Z17estimateDirectionPK6CvPlotS1_")(
      reinterpret_cast<const CvPlot*>(owner.plot),reinterpret_cast<const CvPlot*>(other));
 });
}

extern "C" int x5_unit_xy_direction_v1(void *mod,void *base,x5_unit_query_owner owner,int32_t x,int32_t y,int32_t *out,x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s){
  checkedUnit(s,owner);
  *out=s.get<DirectionTypes(*)(CvGlobals*,int,int)>("_ZN9CvGlobals14getXYDirectionEii")(s.gc,x,y);
 });
}
