#pragma once
#include "CvDLLFlagEntityIFaceBase.h"
#include "CvDLLSymbolIFaceBase.h"
#include <stdexcept>
#include <string>
#include <algorithm>
#include <cstdlib>
#include <memory>
#include "plot_scene.h"
#include "feature.h"
#include "world_flag.h"
#include "CvPlot.h"
#include "coordinates.hpp"

namespace x5plot {


struct Visuals final : CvDLLSymbolIFaceBase, CvDLLFeatureIFaceBase,
                       CvDLLRouteIFaceBase,
                       CvDLLRiverIFaceBase,
                       CvDLLFlagEntityIFaceBase {
#if __has_include("x5_entity_delegate.inc")
#include "x5_entity_delegate.inc"
#endif
  uintptr_t owner;
  void *module,*base;
  x5world::CoordinateReaders<CvPlot> xy;
  Visuals(uintptr_t token,void *mod,void *image):owner(token),module(mod),base(image),xy(x5world::plotCoordinates(mod,image)){}
  template<class T> T *make(int kind,int initial=-1) {
    x5abi::HostCallback callback;
    return static_cast<T*>(x5_plot_create(owner,kind,initial));
  }
  template<class T> void drop(T *&p,bool safe,int kind){
    if(!p)return;
    x5abi::HostCallback callback;
    x5_plot_drop(owner,p,kind);
    if(safe)p=nullptr;
  }
  void attach(void *ptr,int id,int offset,int type,CvPlot *plot){
    if(!plot)throw std::runtime_error("plot visual has no SDK plot");
    const int x=xy.x(plot),y=xy.y(plot);
    x5abi::HostCallback callback;
    x5_plot_init(owner,ptr,id,offset,type,x,y);
  }
  int value(void *ptr,int op,int a=0,int b=0,float f=0) const {
    x5abi::HostCallback callback;
    return x5_plot_value(owner,ptr,op,a,b,f);
  }
  CvSymbol *createSymbol() override {return make<CvSymbol>(X5_P_YIELD);}
  void destroy(CvSymbol *&v,bool safe) override {drop(v,safe,X5_P_YIELD);}
  void init(CvSymbol *v,int id,int off,int type,CvPlot *p) override {attach(v,id,off,type,p);}
  int getID(CvSymbol *p) override {return value(p,X5_P_ID);}
  SymbolTypes getSymbol(CvSymbol *p) override {return static_cast<SymbolTypes>(value(p,X5_P_TYPE));}
  void Hide(CvSymbol *p,bool v) override {value(p,X5_P_HIDE,v);}
  bool IsHidden(CvSymbol *p) override {return value(p,X5_P_HIDDEN)!=0;}
  void setAlpha(CvSymbol *p,float v) override {value(p,X5_P_ALPHA,0,0,v);}
  void setScale(CvSymbol *p,float v) override {value(p,X5_P_SCALE,0,0,v);}
  void updatePosition(CvSymbol *p) override {value(p,X5_P_POSITION);}
  void setTypeYield(CvSymbol *p,int type,int count) override {
    auto *gc=x5info::symbol<CvGlobals*>(module,base,"gGlobals");
    auto high=x5info::symbol<int(*)(const CvGlobals*,const char*)>(module,base,"_ZNK9CvGlobals12getDefineINTEPKc")(gc,"MAX_YIELD_STACK");
    if(high<=0)throw std::runtime_error("invalid SDK MAX_YIELD_STACK");
    value(p,X5_P_YIELD_ROW,type,std::clamp(count,0,high));
  }
  [[noreturn]] static void unavailable(const char *operation = __builtin_FUNCTION()) {
    throw std::runtime_error(std::string("unbound live plot visual callback: ") + operation);
  }
  void destroy(CvFeature *&p, bool safe) override {drop(p,safe,X5_P_FEATURE);}
  void destroy(CvRoute *&p, bool safe) override {drop(p,safe,X5_P_ROUTE);}
  void destroy(CvRiver *&p, bool safe) override {drop(p,safe,X5_P_RIVER);}
  void destroy(CvFlagEntity *&p, bool safe) override {
    if (!p) return;
    x5abi::HostCallback callback;
    x5_world_flag_drop(owner,p);
    if (safe) p=nullptr;
  }

  CvFeature *createFeature() override {return make<CvFeature>(X5_P_FEATURE);}
  void init(CvFeature *p,int id,int off,int type,CvPlot *plot) override {attach(p,id,off,type,plot);}
  FeatureTypes getFeature(CvFeature *p) override {return static_cast<FeatureTypes>(value(p,X5_P_TYPE));}

  void feature(CvFeature *p,int op,const char *node=nullptr,const char *asset=nullptr,bool visible=false) {
    x5abi::HostCallback callback;
    x5_feature_command(owner,p,op,const_cast<char*>(node),const_cast<char*>(asset),visible);
  }
  void setDummyVisibility(CvFeature *p,const char *node,bool show) override {feature(p,X5_FEATURE_VISIBILITY,node,nullptr,show);}
  void addDummyModel(CvFeature *p,const char *node,const char *model) override {feature(p,X5_FEATURE_ADD,node,model);}
  void setDummyTexture(CvFeature *p,const char *node,const char *texture) override {feature(p,X5_FEATURE_TEXTURE,node,texture);}
  CvString pickDummyTag(CvFeature *feature, int x, int y) override {
    char *out;
    { x5abi::HostCallback callback; out=x5_pick_feature_tag(owner,feature,x,y); }
    std::unique_ptr<char, decltype(&std::free)> owned(out, &std::free);
    return CvString(out ? out : "");
  }
  void resetModel(CvFeature *p) override {feature(p,X5_FEATURE_RESET);}
  void Hide(CvFeature *p,bool v) override {value(p,X5_P_HIDE,v);}
  bool IsHidden(CvFeature *p) override {return value(p,X5_P_HIDDEN)!=0;}
  void updatePosition(CvFeature *p) override {value(p,X5_P_POSITION);}

  CvRoute *createRoute() override {return make<CvRoute>(X5_P_ROUTE);}
  void init(CvRoute *p,int id,int off,int type,CvPlot *plot) override {attach(p,id,off,type,plot);}
  RouteTypes getRoute(CvRoute *p) override {return static_cast<RouteTypes>(value(p,X5_P_TYPE));}
  int getConnectionMask(CvRoute *p) override {return value(p,X5_P_CONNECTIONS);}
  void updateGraphicEra(CvRoute *p) override {value(p,X5_P_ERA);}
  void Hide(CvRoute *p,bool v) override {value(p,X5_P_HIDE,v);}
  bool IsHidden(CvRoute *p) override {return value(p,X5_P_HIDDEN)!=0;}
  void updatePosition(CvRoute *p) override {value(p,X5_P_POSITION);}

  CvRiver *createRiver() override {return make<CvRiver>(X5_P_RIVER);}
  void init(CvRiver *p,int id,int off,int type,CvPlot *plot) override {attach(p,id,off,type,plot);}
  void Hide(CvRiver *p,bool v) override {value(p,X5_P_HIDE,v);}
  bool IsHidden(CvRiver *p) override {return value(p,X5_P_HIDDEN)!=0;}
  void updatePosition(CvRiver *p) override {value(p,X5_P_POSITION);}

  CvFlagEntity *create(PlayerTypes player) override {
    x5abi::HostCallback callback;
    return static_cast<CvFlagEntity*>(x5_world_flag_create(owner,int(player)));
  }
  PlayerTypes getPlayer(CvFlagEntity *p) const override {
    x5abi::HostCallback callback;
    return static_cast<PlayerTypes>(x5_world_flag_player(owner,p));
  }
  CvPlot *getPlot(CvFlagEntity *p) const override {
    x5abi::HostCallback callback;
    return static_cast<CvPlot*>(x5_world_flag_plot(owner,p));
  }
  void setPlot(CvFlagEntity *p, CvPlot *plot, bool offset) override {
    x5abi::HostCallback callback;
    x5_world_flag_change(owner,p,X5_FLAG_POSITION,plot,offset);
  }
  void updateUnitInfo(CvFlagEntity *p, const CvPlot *plot, bool offset) override {
    x5abi::HostCallback callback;
    x5_world_flag_change(owner,p,X5_FLAG_UNITS,const_cast<CvPlot*>(plot),offset);
  }
  void updateGraphicEra(CvFlagEntity *p) override {
    x5abi::HostCallback callback;
    x5_world_flag_change(owner,p,X5_FLAG_ERA,nullptr,false);
  }
  void setVisible(CvFlagEntity *p,bool show) override {
    x5abi::HostCallback callback;
    x5_world_flag_change(owner,p,X5_FLAG_VISIBLE,nullptr,show);
  }
};
}
