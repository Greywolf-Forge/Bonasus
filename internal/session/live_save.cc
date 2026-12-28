//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "live_save.h"
#include "save_output.hpp"
#include "CvGameAI.h"
#include "CvMap.h"
#include "CvPlayerAI.h"
#include "CvTeamAI.h"
#include "CvEventReporter.h"

using namespace x5world;
namespace {
CvEventReporter &reporter(const Session &s) {
    return s.get<CvEventReporter &(*)()>("_ZN15CvEventReporter11getInstanceEv")();
}
template <class T>
void write_record(const Session &s, T &record, const char *name, x5save::Output &stream) {
    s.get<void (*)(T *, FDataStreamBase *)>(name)(&record, &stream);
}
}

extern "C" int x5_write_schema_v1(void *module, void *base, x5_write_schema *out, x5_failure *failure) {
    return run(module, base, failure, [&](const Session &s) {
        out->version = s.get<int (*)(const CvGlobals *, const char *)>(
            "_ZNK9CvGlobals12getDefineINTEPKc")(s.gc, "SAVE_VERSION");
        out->players = s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
        out->teams = s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals12getMAX_TEAMSEv")(s.gc);
    });
}
extern "C" int x5_presave_v1(void *module, void *base, x5_failure *failure) {
    return run(module, base, failure, [&](const Session &s) {
        s.get<void (*)(CvEventReporter *)>("_ZN15CvEventReporter7preSaveEv")(&reporter(s));
    });
}
extern "C" int x5_live_write_v1(void *module, void *base, int32_t part, int32_t slot, uintptr_t out,
                                x5_failure *failure) {
    return run(module, base, failure, [&](const Session &s) {
        x5save::Output stream(out);
        switch (part) {
        case X5_WRITE_GAME: {
            auto &g = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
            write_record(s, g, "_ZN8CvGameAI5writeEP15FDataStreamBase", stream);
            break;
        }
        case X5_WRITE_MAP: {
#ifdef X5_AND1091
            auto &m = s.get<CvMapExternal &(*)(CvGlobals *)>("_ZN9CvGlobals14getMapExternalEv")(s.gc);
            write_record(s, m, "_ZN13CvMapExternal5writeEP15FDataStreamBase", stream);
#else
            auto &m = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
            write_record(s, m, "_ZN5CvMap5writeEP15FDataStreamBase", stream);
#endif
            break;
        }
        case X5_WRITE_TEAM: {
            const int count = s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals12getMAX_TEAMSEv")(s.gc);
            if (slot < 0 || slot >= count)
                throw std::runtime_error("invalid SDK team slot");
            auto &team = s.get<CvTeamAI &(*)(TeamTypes)>("_ZN8CvTeamAI13getTeamNonInlE9TeamTypes")(
                TeamTypes(slot));
            write_record(s, team, "_ZN8CvTeamAI5writeEP15FDataStreamBase", stream);
            break;
        }
        case X5_WRITE_PLAYER: {
            const int count = s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
            if (slot < 0 || slot >= count)
                throw std::runtime_error("invalid SDK player slot");
            auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
                "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(slot));
            write_record(s, player, "_ZN10CvPlayerAI5writeEP15FDataStreamBase", stream);
            break;
        }
        case X5_WRITE_STATS:
            write_record(s, reporter(s), "_ZN15CvEventReporter15writeStatisticsEP15FDataStreamBase",
                         stream);
            break;
        case X5_WRITE_CHECKSUM: {
            const auto &core = s.core();
            stream.WriteString(core.getAdminPassword());
            stream.WriteString(core.getGamePassword());
            auto password = s.get<const CvWString &(*)(const CvInitCore *, PlayerTypes)>(
                "_ZNK10CvInitCore14getCivPasswordE11PlayerTypes");
            int n = s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
            for (int i = 0; i < n; ++i)
                stream.WriteString(password(&core, PlayerTypes(i)));
            break;
        }
        default:
            throw std::runtime_error("unknown SDK save section");
        }
    });
}
