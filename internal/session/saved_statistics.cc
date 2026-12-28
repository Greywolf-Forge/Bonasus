//go:build bts319 && linux && amd64 && cgo

#include "saved_statistics.h"
#include "world_bridge.hpp"
#include "save_input.hpp"
#include "CvEventReporter.h"
#include "CvGameAI.h"
#include <cstdlib>
#include <cstring>

using namespace x5world;
namespace {
struct Stats {
    std::vector<CvStatBase*> fields;
    ~Stats(){for(auto *v:fields)delete v;}
};
CvEventReporter& reporter(const Session&s){
    return s.get<CvEventReporter&(*)()>("_ZN15CvEventReporter11getInstanceEv")();
}
}


class CyStatistics {
public:
    static CvStatistics* source(CvEventReporter& r) { return &r.m_kStatistics; }
};

extern "C" int x5_player_stat_v1(void* module, void* base, int32_t field,
                                 int32_t player, int32_t index, int32_t* value, x5_failure* e) {
    return run(module, base, e, [&](const Session& s) {
        if (player < 0 || player >= s.playerCount())
            throw std::out_of_range("statistics player outside SDK domain");


        const char* count = nullptr;
        switch (field) {
        case X5_STAT_CITIES_BUILT:
        case X5_STAT_CITIES_RAZED:
        case X5_STAT_GOLDEN_AGES:
        case X5_STAT_TIME_PLAYED: break;
        case X5_STAT_UNITS_BUILT:
        case X5_STAT_UNITS_KILLED:
        case X5_STAT_UNITS_LOST: count = "_ZN9CvGlobals15getNumUnitInfosEv"; break;
        case X5_STAT_BUILDINGS_BUILT: count = "_ZN9CvGlobals19getNumBuildingInfosEv"; break;
        case X5_STAT_RELIGION_FOUNDED: count = "_ZN9CvGlobals19getNumReligionInfosEv"; break;
        default: throw std::invalid_argument("unknown player statistic");
        }
        if (count && (index < 0 || index >= s.get<int(*)(CvGlobals*)>(count)(s.gc)))
            throw std::out_of_range("statistics index outside SDK domain");
        auto* record = s.get<CvPlayerRecord*(*)(CvStatistics*,int)>(
            "_ZN12CvStatistics15getPlayerRecordEi")(CyStatistics::source(reporter(s)), player);
        if (!record) throw std::runtime_error("missing SDK player record");
        using Scalar = int(*)(const CvPlayerRecord*);
        using Unit = int(*)(const CvPlayerRecord*,int);
        switch (field) {
        case X5_STAT_CITIES_BUILT:
            *value = s.get<Scalar>("_ZNK14CvPlayerRecord17getNumCitiesBuiltEv")(record); break;
        case X5_STAT_CITIES_RAZED:
            *value = s.get<Scalar>("_ZNK14CvPlayerRecord17getNumCitiesRazedEv")(record); break;
        case X5_STAT_GOLDEN_AGES:
            *value = s.get<Scalar>("_ZNK14CvPlayerRecord16getNumGoldenAgesEv")(record); break;
        case X5_STAT_TIME_PLAYED:
            *value = s.get<Scalar>("_ZNK14CvPlayerRecord16getMinutesPlayedEv")(record); break;
        case X5_STAT_UNITS_BUILT:
            *value = s.get<Unit>("_ZNK14CvPlayerRecord16getNumUnitsBuiltEi")(record, index); break;
        case X5_STAT_UNITS_KILLED:
            *value = s.get<Unit>("_ZNK14CvPlayerRecord17getNumUnitsKilledEi")(record, index); break;
        case X5_STAT_UNITS_LOST:
            *value = s.get<Unit>("_ZNK14CvPlayerRecord20getNumUnitsWasKilledEi")(record, index); break;
        case X5_STAT_BUILDINGS_BUILT:
            *value = s.get<int(*)(const CvPlayerRecord*,BuildingTypes)>(
                "_ZNK14CvPlayerRecord20getNumBuildingsBuiltE13BuildingTypes")(record, BuildingTypes(index)); break;
        case X5_STAT_RELIGION_FOUNDED:
            *value = s.get<bool(*)(const CvPlayerRecord*,ReligionTypes)>(
                "_ZNK14CvPlayerRecord18getReligionFoundedE13ReligionTypes")(record, ReligionTypes(index)); break;
        }
    });
}

extern "C" int x5_reset_saved_statistics_v1(void *module,void *base,x5_failure *e){
    return run(module,base,e,[&](const Session&s){
        s.get<void(*)(CvEventReporter*)>("_ZN15CvEventReporter15resetStatisticsEv")(&reporter(s));
    });
}
extern "C" int x5_read_saved_statistics_v1(void *module,void *base,uintptr_t token,x5_saved_stats *out,x5_failure *e){
    return run(module,base,e,[&](const Session&s){
        auto& r=reporter(s);
        x5save::Input in(token);
        s.get<void(*)(CvEventReporter*,FDataStreamBase*)>("_ZN15CvEventReporter14readStatisticsEP15FDataStreamBase")(&r,&in);
        Stats data;
        s.get<void(*)(CvEventReporter*,std::vector<CvStatBase*>&)>("_ZN15CvEventReporter17getGameStatisticsERSt6vectorIP10CvStatBaseSaIS2_EE")(&r,data.fields);
        const CvString *map=nullptr;
        int seen=0;
        for(const auto *field:data.fields) {
            if(!field)throw std::runtime_error("empty SDK game statistic");
            const auto &key=field->m_strKey;
            if(key=="mapname"){map=&static_cast<const CvStatString*>(field)->m_strValue; seen|=1;}
            else if(key=="era"){out->era=static_cast<const CvStatInt*>(field)->m_iValue;seen|=2;}
            else if(key=="numunittypes"){out->units=static_cast<const CvStatInt*>(field)->m_iValue;seen|=4;}
            else if(key=="numbuildingtypes"){out->buildings=static_cast<const CvStatInt*>(field)->m_iValue;seen|=8;}
            else if(key=="numreligiontypes"){out->religions=static_cast<const CvStatInt*>(field)->m_iValue;seen|=16;}
        }
        if(seen!=31)throw std::runtime_error("incomplete native game statistics");
        if(!map->empty()) {
            out->map=static_cast<char*>(std::malloc(map->size()));
            if(!out->map)throw std::bad_alloc();
            std::memcpy(out->map,map->data(),map->size());out->count=map->size();
        }
    });
}

extern "C" int x5_victory_stat_v1(void *mod, void *base, x5_victory_stat *v,
                                  x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto &g =
        s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    v->multiplayer =
        s.get<bool (*)(const CvGame *)>("_ZNK6CvGame17isGameMultiPlayerEv")(&g);
    v->reporting = s.core().getStatReporting();
    v->winner =
        s.get<TeamTypes (*)(const CvGame *)>("_ZNK6CvGame9getWinnerEv")(&g);
    v->victory = s.get<VictoryTypes (*)(const CvGame *)>(
        "_ZNK6CvGame10getVictoryEv")(&g);
    v->state = s.get<GameStateTypes (*)(const CvGame *)>(
        "_ZNK6CvGame12getGameStateEv")(&g);
    v->turn = s.get<int (*)(CvGame *)>("_ZN6CvGame11getGameTurnEv")(&g);
    if (v->victory >= 0) {
      auto &rows = s.infos<CvVictoryInfo>("_ZN9CvGlobals14getVictoryInfoEv");
      v->type = s.get<x5info::GetType>("_ZNK10CvInfoBase7getTypeEv")(
          rows.at(v->victory));
    }
  });
}
