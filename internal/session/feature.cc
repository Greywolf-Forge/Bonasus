//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "CvPlot.h"
#include "CvMap.h"
#include "feature.h"
#include <cstdlib>
#include <cstring>
using namespace x5world;
namespace {
const CvArtInfoFeature *art(const Session &s,int id){
  const auto *row=s.infos<CvFeatureInfo>("_ZN9CvGlobals14getFeatureInfoEv").at(id);
  if (!row) throw std::runtime_error("absent SDK feature info");
  auto *v=s.get<const CvArtInfoFeature*(*)(const CvFeatureInfo*)>("_ZNK13CvFeatureInfo10getArtInfoEv")(row);
  if(!v)throw std::runtime_error("absent SDK feature art");
  return v;
}
void varietyIndex(const Session&s,const CvArtInfoFeature *v,int index){
  const int n=s.get<int(*)(const CvArtInfoFeature*)>("_ZNK16CvArtInfoFeature15getNumVarietiesEv")(v);
  if(index<0||index>=n)throw std::runtime_error("feature variety outside active ArtInfo");
}
}
extern "C" int x5_feature_source(void *m,void *base,int x,int y,int id,x5_feature_art*out,x5_failure*f){
  return run(m,base,f,[&](const Session&s){
    auto &map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
    const auto *plot=s.get<CvPlot*(*)(const CvMap*,int,int)>("_ZNK5CvMap4plotEii")(&map,x,y);
    const auto xy = s.plots();
    if(!plot || xy.x(plot)!=x || xy.y(plot)!=y)throw std::runtime_error("feature outside live map");
    if(s.get<FeatureTypes(*)(const CvPlot*)>("_ZNK6CvPlot14getFeatureTypeEv")(plot)!=id)throw std::runtime_error("feature no longer belongs to SDK plot");
    out->holder=s.get<CvFeature*(*)(const CvPlot*)>("_ZNK6CvPlot16getFeatureSymbolEv")(plot);
    out->variety=s.get<int(*)(const CvPlot*)>("_ZNK6CvPlot17getFeatureVarietyEv")(plot);
    const auto *a=art(s,id);varietyIndex(s,a,out->variety);
    auto &v=s.get<const CvArtInfoFeature::FeatureVariety&(*)(const CvArtInfoFeature*,int)>("_ZNK16CvArtInfoFeature10getVarietyEi")(a,out->variety);
    if(!v.getNumArtPieces() || !v.getFeatureArtPiece(0).getNumArtModels())throw std::runtime_error("feature has no source body");
    const auto &first=v.getFeatureArtPiece(0).getArtModel(0);
    out->path=first.getModelFile().c_str();out->quarter=int(first.getRotation());
    out->animated=s.get<bool(*)(const CvArtInfoFeature*)>("_ZNK16CvArtInfoFeature10isAnimatedEv")(a);
    out->light=s.get<LightTypes(*)(const CvArtInfoFeature*)>("_ZNK16CvArtInfoFeature12getLightTypeEv")(a);
    out->scale=s.get<float(*)(const CvScalableInfo*)>("_ZNK14CvScalableInfo8getScaleEv")(a);
  });
}
extern "C" int x5_feature_tag(void*m,void*base,int id,int index,int reverse,const char *tag,char **out,x5_failure*f){
 return run(m,base,f,[&](const Session&s){
   const auto *a=art(s,id);varietyIndex(s,a,index);
   const auto &v=s.get<const CvArtInfoFeature::FeatureVariety&(*)(const CvArtInfoFeature*,int)>("_ZNK16CvArtInfoFeature10getVarietyEi")(a,index);
   const CvString result=reverse ? v.getFeatureDummyTag(CvString(tag)) : v.getFeatureDummyNodeName(CvString(tag));
   *out=static_cast<char*>(std::malloc(result.size()+1));
   if(!*out)throw std::bad_alloc();
   std::memcpy(*out,result.c_str(),result.size()+1);
 });
}
