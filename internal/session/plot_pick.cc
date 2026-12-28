//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "ground_input.h"
#include "CvDLLUtilityIFaceBase.h"
#include "CvDLLPythonIFaceBase.h"
#include "CvEventReporter.h"
#include "CyPlot.h"
#include <type_traits>



extern "C" int x5_can_pick_plot_v1(void *mod, void *base, void *plot,
                                   int32_t *value, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto *dll = s.get<CvDLLUtilityIFaceBase *(*)(CvGlobals *)>(
        "_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
    auto *python = dll->getPythonIFace();
    if (!python || !python->isInitialized() || !PyGILState_Check())
      throw std::runtime_error("plot pick outside active Python owner");
    static_assert(std::is_trivially_destructible_v<CyPlot>);
    alignas(CyPlot) unsigned char storage[sizeof(CyPlot)];
    auto *cy = reinterpret_cast<CyPlot *>(storage);
    s.get<void (*)(CyPlot *, CvPlot *)>("_ZN6CyPlotC1EP6CvPlot")(
        cy, static_cast<CvPlot *>(plot));
    void *item = python->makePythonObject(cy);
    void *args = python->MakeFunctionArgs(&item, 1);
    if (!args)
      throw std::runtime_error("cannot construct canPickPlot tuple");
#ifdef X5_AND1091
    long result{};
    if (python->callFunction("CvGameInterface", "canPickPlot", args, &result)) {
      if (result < INT32_MIN || result > INT32_MAX)
        throw std::runtime_error("canPickPlot result outside int32");
      *value = static_cast<int32_t>(result);
    }
#else
    python->callFunction("CvGameInterface", "canPickPlot", args, value);
#endif
  });
}
extern "C" int x5_report_picked_plot_v1(void *mod, void *base, void *plot,
                                        x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto &reporter =
        s.get<CvEventReporter &(*)()>("_ZN15CvEventReporter11getInstanceEv")();
    s.get<void (*)(CvEventReporter *, CvPlot *)>(
        "_ZN15CvEventReporter10plotPickedEP6CvPlot")(
        &reporter, static_cast<CvPlot *>(plot));
  });
}
