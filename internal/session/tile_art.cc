//go:build bts319 && linux && amd64 && cgo

#include "tile_art.h"
#include "world_bridge.hpp"
#include "CvMap.h"
#include "CvPlot.h"

using namespace x5world;

extern "C" int x5_art_read(void *mod,void *base,int x,int y,x5_art_area *out,x5_failure *f) {
    return run(mod,base,f,[&](const Session &s) {
        auto &map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
        out->width=s.get<int(*)(const CvMap*)>("_ZNK5CvMap12getGridWidthEv")(&map);
        out->height=s.get<int(*)(const CvMap*)>("_ZNK5CvMap13getGridHeightEv")(&map);
        out->wrap_x=s.wrapsX(map);
        out->wrap_y=s.wrapsY(map);
        if(x<0 || y<0 || x>=out->width || y>=out->height)throw std::runtime_error("tile callback outside active SDK map");
        auto plot=s.get<CvPlot*(*)(const CvMap*,int,int)>("_ZNK5CvMap4plotEii");
        auto feature=s.get<FeatureTypes(*)(const CvPlot*)>("_ZNK6CvPlot14getFeatureTypeEv");
        auto variety=s.get<int(*)(const CvPlot*)>("_ZNK6CvPlot17getFeatureVarietyEv");
        auto water=s.get<bool(*)(const CvPlot*)>("_ZNK6CvPlot7isWaterEv");
        auto lake=s.get<bool(*)(const CvPlot*)>("_ZNK6CvPlot6isLakeEv");
        auto art=s.get<const CvArtInfoFeature*(*)(const CvFeatureInfo*)>("_ZNK13CvFeatureInfo10getArtInfoEv");
        auto family=s.get<TileArtTypes(*)(const CvArtInfoFeature*)>("_ZNK16CvArtInfoFeature14getTileArtTypeEv");
        auto &infos=s.infos<CvFeatureInfo>("_ZN9CvGlobals14getFeatureInfoEv");
        const auto xy = s.plots();
        size_t i=0;
        for(int dy=-2;dy<=2;++dy)for(int dx=-2;dx<=2;++dx,++i){
            auto *p=plot(&map,x+dx,y+dy);
            if(!p)continue;
            auto &r=out->cells[i];
            r.present=1;r.x=xy.x(p);r.y=xy.y(p);
            r.water=water(p);r.lake=lake(p);r.feature=feature(p);r.variety=-1;r.family=-1;
            if(r.feature==NO_FEATURE)continue;
            if(r.feature<0 || size_t(r.feature)>=infos.size() || !infos[r.feature])throw std::runtime_error("invalid feature on SDK plot");
            auto *a=art(infos[r.feature]);
            if(!a)throw std::runtime_error("missing ArtInfo for live feature");
            r.family=family(a);r.variety=variety(p);
        }
    });
}

extern "C" int x5_art_piece(void *mod,void *base,int feature,int variety,int mask,x5_art_model **rows,int *count,x5_failure *f) {
    return run(mod,base,f,[&](const Session &s){
        auto &infos=s.infos<CvFeatureInfo>("_ZN9CvGlobals14getFeatureInfoEv");
        if(feature<0 || size_t(feature)>=infos.size() || !infos[feature])throw std::runtime_error("tile feature outside active catalog");
        auto *a=s.get<const CvArtInfoFeature*(*)(const CvFeatureInfo*)>("_ZNK13CvFeatureInfo10getArtInfoEv")(infos[feature]);
        if(!a || variety<0 || variety>=s.get<int(*)(const CvArtInfoFeature*)>("_ZNK16CvArtInfoFeature15getNumVarietiesEv")(a))throw std::runtime_error("feature variety outside actual ArtInfo");
        auto &v=s.get<const CvArtInfoFeature::FeatureVariety&(*)(const CvArtInfoFeature*,int)>("_ZNK16CvArtInfoFeature10getVarietyEi")(a,variety);
        if(!v.getNumArtPieces())throw std::runtime_error("SDK feature variety contains no art pieces");
        auto &selected=v.getFeatureArtPieceFromConnectionMask(mask);
        const int n=selected.getNumArtModels();
        if(n<=0)throw std::runtime_error("selected SDK feature piece has no models");
        auto out=std::make_unique<x5_art_model[]>(n);
        const bool animated=s.get<bool(*)(const CvArtInfoFeature*)>("_ZNK16CvArtInfoFeature10isAnimatedEv")(a);
        const bool river=s.get<bool(*)(const CvArtInfoFeature*)>("_ZNK16CvArtInfoFeature10isRiverArtEv")(a);
        for(int i=0;i<n;++i){
            const auto &m=selected.getArtModel(i);
            out[i]={m.getModelFile().c_str(),int(m.getRotation()),int(animated),int(river)};
        }
        *count=n;*rows=out.release();
    });
}
extern "C" void x5_art_models_drop(x5_art_model *rows){delete[] rows;}
