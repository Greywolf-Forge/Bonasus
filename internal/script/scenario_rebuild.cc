//go:build bts319 && linux && amd64 && cgo

#include "../session/world_bridge.hpp"

#include "CyMap.h"
#include "x5_init_core.inc"
#include <climits>
#include <pybind11/pybind11.h>
#include <type_traits>
namespace py = pybind11;

namespace {



template <class... Axes>
using Rebuild = void (CyMap::*)(int, int, Axes..., int, int, bool, bool,
                                WorldSizeTypes, ClimateTypes, SeaLevelTypes,
                                int, CustomMapOptionTypes *);

template <class... Axes>
void bindRebuild(PyObject *loader, x5world::Session &sdk, const char *symbol) {
  static_assert(std::is_same_v<decltype(&CyMap::rebuild), Rebuild<Axes...>>);
  using Fn =
      void (*)(CyMap *, int, int, Axes..., int, int, bool, bool, WorldSizeTypes,
               ClimateTypes, SeaLevelTypes, int, CustomMapOptionTypes *);
  const auto fn = sdk.get<Fn>(symbol);
  const auto *ti = sdk.get<const std::type_info *>("_ZTI5CyMap");
  auto ext = py::reinterpret_borrow<py::module_>(loader);
  ext.def("scenario_rebuild",
          [ti, fn](py::object self, int w, int h, Axes... axes, int top,
                   int bottom, bool wrapX, bool wrapY, int world, int climate,
                   int sea, int count, py::object options) {
            auto *type = py::detail::get_type_info(*ti);
            if (!type || !PyObject_TypeCheck(self.ptr(), type->type))
              throw std::runtime_error("expected live SDK CyMap");
            auto holder = reinterpret_cast<py::detail::instance *>(self.ptr())
                              ->get_value_and_holder(type);
            if (!holder.value_ptr() || !holder.instance_registered())
              throw std::runtime_error("unbound CyMap");
            if (w <= 0 || h <= 0 || w > INT_MAX / h || count < 0)
              throw std::runtime_error("invalid CyMap signed dimensions");
            std::vector<CustomMapOptionTypes> values;
            if (!options.is_none()) {
              auto seq = py::reinterpret_borrow<py::sequence>(options);
              if (py::len(seq) != size_t(count))
                throw std::runtime_error("CyMap custom-option count mismatch");
              for (auto v : seq)
                values.push_back(CustomMapOptionTypes(
                    py::int_(v.attr("__int__")()).cast<int>()));
            } else if (count != 0 && !X5_REBUILD_NULL_PRESERVES_OPTIONS)
              throw std::runtime_error("CyMap custom-option array is missing");
            fn(holder.value_ptr<CyMap>(), w, h, axes..., top, bottom, wrapX,
               wrapY, WorldSizeTypes(world), ClimateTypes(climate),
               SeaLevelTypes(sea), count,
               values.empty() ? nullptr : values.data());
          });
}
}

void x5_bind_scenario_rebuild(PyObject *loader, void *mod, void *base) {
  x5world::Session sdk(mod, base);
  if constexpr (std::is_same_v<decltype(&CyMap::rebuild), Rebuild<>>) {
    bindRebuild<>(loader, sdk,
                  "_ZN5CyMap7rebuildEiiiibb14WorldSizeTypes12ClimateTypes13SeaL"
                  "evelTypesiP20CustomMapOptionTypes");
  } else {
    bindRebuild<int, int>(loader, sdk,
                          "_ZN5CyMap7rebuildEiiiiiibb14WorldSizeTypes12ClimateT"
                          "ypes13SeaLevelTypesiP20CustomMapOptionTypes");
  }
}
