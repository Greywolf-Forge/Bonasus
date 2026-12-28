//go:build bts319 && linux && amd64 && cgo

#include "terrain_view.h"
#include "world_bridge.hpp"

#include "CvArtFileMgr.h"
#include "CvInfoWater.h"
#include "CvMap.h"
#include "CvPlot.h"
#include <memory>
#include <unordered_map>
using namespace x5world;
namespace {
struct Observations {
    std::vector<x5_surface_plot> plots;
    std::vector<x5_surface_material> materials;
    std::vector<x5_surface_variant> variants;
};
void readWaterScalars(const Session &s, const CvWaterPlaneInfo *source,
                      float &u, float &v, float &scale, float *alpha) {
    using Getter = float (*)(const CvWaterPlaneInfo *);
    u = s.get<Getter>("_ZNK16CvWaterPlaneInfo21getTextureScrollRateUEv")(source);
    v = s.get<Getter>("_ZNK16CvWaterPlaneInfo21getTextureScrollRateVEv")(source);
    scale = s.get<Getter>("_ZNK16CvWaterPlaneInfo17getTextureScalingEv")(source);
    if (alpha)
        *alpha = s.get<Getter>("_ZNK16CvWaterPlaneInfo16getMaterialAlphaEv")(source);
}
}


extern "C" int x5_terrain_plane_v1(void *mod, void *base, int32_t index,
                                    x5_terrain_plane_info *out, x5_failure *err) {
    return run(mod, base, err, [&](const Session &s) {
        auto &planes = s.infos<CvTerrainPlaneInfo>("_ZN9CvGlobals19getTerrainPlaneInfoEv");
        if (!out || planes.size() > INT32_MAX)
            throw std::runtime_error("invalid SDK terrain plane catalog");
        *out = {};
        out->count = planes.size();
        if (index == -1)
            return;
        if (index < 0 || size_t(index) >= planes.size() || !planes[index])
            throw std::runtime_error("missing SDK terrain plane");
        using Flag = bool (*)(const CvTerrainPlaneInfo *);
        using Value = float (*)(const CvTerrainPlaneInfo *);
        using Texture = const char *(*)(const CvTerrainPlaneInfo *);
        using Fog = FogTypes (*)(const CvTerrainPlaneInfo *);
        auto *p = planes[index];
        out->visible = s.get<Flag>("_ZNK18CvTerrainPlaneInfo9isVisibleEv")(p);
        out->z = s.get<Value>("_ZNK18CvTerrainPlaneInfo10getZHeightEv")(p);
        if (!out->visible)
            return;
        out->ground = s.get<Flag>("_ZNK18CvTerrainPlaneInfo13isGroundPlaneEv")(p);
        out->alpha = s.get<Value>("_ZNK18CvTerrainPlaneInfo16getMaterialAlphaEv")(p);
        out->close_alpha = s.get<Value>("_ZNK18CvTerrainPlaneInfo13getCloseAlphaEv")(p);
        out->texture = s.get<Texture>("_ZNK18CvTerrainPlaneInfo14getBaseTextureEv")(p);
        out->scale_u = s.get<Value>("_ZNK18CvTerrainPlaneInfo18getTextureScalingUEv")(p);
        out->scale_v = s.get<Value>("_ZNK18CvTerrainPlaneInfo18getTextureScalingVEv")(p);
        out->rate_u = s.get<Value>("_ZNK18CvTerrainPlaneInfo21getTextureScrollRateUEv")(p);
        out->rate_v = s.get<Value>("_ZNK18CvTerrainPlaneInfo21getTextureScrollRateVEv")(p);
        switch (s.get<Fog>("_ZNK18CvTerrainPlaneInfo10getFogTypeEv")(p)) {
        case FOG_TYPE_NONE: out->fog = 0; break;
        case FOG_TYPE_PARALLEL: out->fog = 1; break;
        case FOG_TYPE_PROJECTED: out->fog = 2; break;
        default: throw std::runtime_error("unknown SDK terrain plane fog mode");
        }
    });
}

extern "C" int x5_water_plane_read_v1(void *mod, void *base, size_t index,
                                      int32_t alpha, x5_water_plane_sample_v1 *out,
                                      x5_failure *err) {
    return run(mod, base, err, [&](const Session &s) {
        auto &water = s.infos<CvWaterPlaneInfo>("_ZN9CvGlobals17getWaterPlaneInfoEv");
        if (!out || index >= water.size() || !water[index])
            throw std::runtime_error("missing reached CvWaterPlaneInfo");
        *out = {};
        readWaterScalars(s, water[index], out->u, out->v, out->scale,
                         alpha ? &out->alpha : nullptr);
    });
}
extern "C" int x5_surface_observe(void *mod, void *base, int32_t width,
                                  int32_t height, x5_surface_data *out,
                                  x5_failure *err) {
    return run(mod, base, err, [&](const Session &s) {
        auto result = std::make_unique<Observations>();
        auto &map =
            s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
        auto size =
            s.get<int (*)(const CvMap *)>("_ZNK5CvMap8numPlotsEv")(&map);
        if (width <= 0 || height <= 0 ||
            static_cast<int64_t>(width) * height != size)
            throw std::runtime_error("SDK terrain dimensions changed");
        auto lookup =
            s.get<CvPlot *(*)(const CvMap *, int)>("_ZNK5CvMap11plotByIndexEi");
        auto plot_kind =
            s.get<PlotTypes (*)(const CvPlot *)>("_ZNK6CvPlot11getPlotTypeEv");
        auto terrain = s.get<TerrainTypes (*)(const CvPlot *)>(
            "_ZNK6CvPlot14getTerrainTypeEv");
        auto renderWater = s.get<int (*)(const CvGlobals *, const char *)>(
            "_ZNK9CvGlobals12getDefineINTEPKc")(s.gc, "RENDER_WATER");
        auto mask=s.get<bool(*)(const CvPlot*)>("_ZNK6CvPlot11isRiverMaskEv");
        auto north=s.get<bool(*)(const CvPlot*)>("_ZNK6CvPlot10isNOfRiverEv");
        auto west=s.get<bool(*)(const CvPlot*)>("_ZNK6CvPlot10isWOfRiverEv");
        auto iswater = s.get<bool (*)(const CvPlot *)>("_ZNK6CvPlot7isWaterEv");
        auto islake = s.get<bool (*)(const CvPlot *)>("_ZNK6CvPlot6isLakeEv");
        result->plots.reserve(size);
        for (int i = 0; i < size; ++i) {
            auto *p = lookup(&map, i);
            if (!p)
                throw std::runtime_error("missing SDK terrain plot");
          result->plots.push_back({plot_kind(p), terrain(p),
                                   renderWater && iswater(p),
                                   renderWater && islake(p), mask(p), north(p), west(p)});
        }
        auto &arts =
            s.get<CvArtFileMgr &(*)()>("_ZN12CvArtFileMgr11GetInstanceEv")()
                .getTerrainArtInfo();
        auto type = s.get<const char *(*)(const CvInfoBase *)>(
            "_ZNK10CvInfoBase7getTypeEv");
        std::unordered_map<std::string, CvArtInfoTerrain *> by_tag;
        for (auto *art : arts) {
            const auto *name = art ? type(art) : nullptr;
            if (!name || !*name)
                continue;
            if (!by_tag.emplace(name, art).second)
                throw std::runtime_error("duplicate SDK terrain art tag");
        }
        auto art_tag = s.get<const char *(*)(const CvTerrainInfo *)>(
            "_ZNK13CvTerrainInfo15getArtDefineTagEv");
        auto diffuse = s.get<const char *(*)(CvArtInfoTerrain *)>(
            "_ZN16CvArtInfoTerrain14getBaseTextureEv");
        auto grid = s.get<const char *(*)(CvArtInfoTerrain *)>(
            "_ZN16CvArtInfoTerrain14getGridTextureEv");
        auto detail = s.get<const char *(*)(CvArtInfoTerrain *)>(
            "_ZN16CvArtInfoTerrain16getDetailTextureEv");
        auto layer = s.get<int (*)(CvArtInfoTerrain *)>(
            "_ZN16CvArtInfoTerrain13getLayerOrderEv");
        auto alpha = s.get<bool (*)(CvArtInfoTerrain *)>(
            "_ZN16CvArtInfoTerrain14useAlphaShaderEv");
        auto blends =
            s.get<CvTextureBlendSlotList &(*)(CvArtInfoTerrain *, int)>(
                "_ZN16CvArtInfoTerrain12getBlendListEi");
        for (auto *info :
             s.infos<CvTerrainInfo>("_ZN9CvGlobals14getTerrainInfoEv")) {
            if (!info)
                throw std::runtime_error("null SDK TerrainInfo");
            x5_surface_material row{};
            row.type = type(info);
            row.tag = art_tag(info);
            auto it = by_tag.find(row.tag ? row.tag : "");
            if (it != by_tag.end()) {
                auto *art = it->second;
                row.base_texture = diffuse(art);
                row.grid_texture = grid(art);
                row.detail = detail(art);
                row.order = layer(art);
                row.alpha = alpha(art);
                for (int mask = 1; mask <= 15; ++mask) {
                    auto &list = blends(art, mask);
                    row.blends[mask - 1] = {result->variants.size(),
                                            list.size()};
                    for (const auto &v : list)
                        result->variants.push_back({v.first, v.second});
                }
            }
            result->materials.push_back(row);
        }
        *out = {result.get(),
                result->plots.data(),
                result->materials.data(),
                result->variants.data(),
                result->plots.size(),
                result->materials.size(),
                result->variants.size()};


        auto &infos=s.infos<CvLandscapeInfo>("_ZN9CvGlobals16getLandscapeInfoEv");
        if(infos.empty()||!infos[0])throw std::runtime_error("missing SDK landscape Info0");
        using CellCount=int (*)(const CvLandscapeInfo *);
        out->nominal_vertices_x=s.get<CellCount>("_ZNK15CvLandscapeInfo20getHorizontalVertCntEv")(infos[0]);
        out->nominal_vertices_y=s.get<CellCount>("_ZNK15CvLandscapeInfo18getVerticalVertCntEv")(infos[0]);
        out->render_water = renderWater;
        if (renderWater) {
          auto &water =
              s.infos<CvWaterPlaneInfo>("_ZN9CvGlobals17getWaterPlaneInfoEv");
          if (water.empty() || !water[0])
            throw std::runtime_error(
                "RENDER_WATER requires a first CvWaterPlaneInfo");
          using WaterPath = const char *(*)(const CvWaterPlaneInfo *);
          auto *source = water[0];
          out->water_base =
              s.get<WaterPath>("_ZNK16CvWaterPlaneInfo14getBaseTextureEv")(source);
          out->water_coast = s.get<WaterPath>(
              "_ZNK16CvWaterPlaneInfo20getTransitionTextureEv")(source);
          readWaterScalars(s, source, out->water_u, out->water_v,
                           out->water_scale, &out->water_alpha);
        }
        result.release();
    });
}
extern "C" void x5_surface_drop(void *p) {
    delete static_cast<Observations *>(p);
}
