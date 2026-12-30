//go:build bts319 && linux && amd64 && cgo

#include "../session/world_bridge.hpp"
#include "../session/replay.h"
#include "CvGameAI.h"
#include "CyReplayInfo.h"
#include <pybind11/pybind11.h>
#include <cmath>
#include <cstdint>
#include <thread>

namespace py = pybind11;
namespace {


struct ReplayLayout : CvReplayInfo {
#ifdef X5_REPLAY_MINIMAP_SIDE
    static int byteCount(const CvReplayInfo& info) {
        int64_t side=info.*(&ReplayLayout::m_iMinimapSize);
        if(side<=0 || side*side/2>INT32_MAX) throw std::runtime_error("invalid archived minimap side");
        return int(side*side/2);
    }
#else
    static int byteCount(const CvReplayInfo& info) { return info.*(&ReplayLayout::m_nMinimapSize); }
#endif
};
}
void x5_bind_replay_maps(PyObject *module, PyObject *loader, void *provider, void *base) {
    const auto owner = std::this_thread::get_id();
    const auto check = [owner] {
        if (std::this_thread::get_id() != owner) throw std::runtime_error("replay access off SDK owner");
    };
    const x5world::Session sdk(provider, base);
    auto native = sdk.get<const std::type_info *>("_ZTI12CyReplayInfo");
    auto extract = py::cpp_function([check, sdk, native](py::handle obj, int kind) {
        check();
        const auto *type = py::detail::get_type_info(*native);
        if (!type || Py_TYPE(obj.ptr()) != type->type)
            throw std::runtime_error("expected original SDK CyReplayInfo");
        const auto holder = reinterpret_cast<py::detail::instance*>(obj.ptr())->get_value_and_holder(type);
        if (!holder.value_ptr() || !holder.instance_registered())
            throw std::runtime_error("uninitialized native replay");
        auto *wrapper = holder.value_ptr<CyReplayInfo>();
        auto *info = wrapper->getReplayInfo();
        if (!info) throw std::runtime_error("empty native replay");



        if (kind != 1 && kind != 2)
            throw std::runtime_error("standalone replay has no archived minimap");
        if (kind == 1) {
            auto *game = sdk.get<CvGame*(*)(CvGlobals*)>("_ZN9CvGlobals14getGamePointerEv")(sdk.gc);
            if (!game || info != sdk.get<CvReplayInfo*(*)(const CvGame*)>("_ZNK6CvGame13getReplayInfoEv")(game))
                throw std::runtime_error("expired game-owned replay");
        }
        const int count = ReplayLayout::byteCount(*info);
        if(count<=0) throw std::runtime_error("invalid archived minimap byte count");
        const auto side=static_cast<int>(std::sqrt(static_cast<double>(count)*2));
        if (side%4 || int64_t(side)*side/2!=count)
            throw std::runtime_error("archived bytes do not describe a complete original BC1 square");
        using Field = int (*)(const CvReplayInfo *);
        const auto width=sdk.get<Field>("_ZNK12CvReplayInfo11getMapWidthEv")(info);
        const auto height=sdk.get<Field>("_ZNK12CvReplayInfo12getMapHeightEv")(info);
        const auto *pixels=sdk.get<const unsigned char *(*)(const CvReplayInfo*)>("_ZNK12CvReplayInfo16getMinimapPixelsEv")(info);
        if(!pixels || width<=0 || height<=0) throw std::runtime_error("archive has no map texture");
        py::bytes data(reinterpret_cast<const char*>(pixels),count);
        auto view=py::reinterpret_steal<py::object>(PyMemoryView_FromObject(data.ptr()));
        if(!view) throw py::error_already_set();
        return py::make_tuple(width,height,side,std::move(view));
    });
    auto generation=py::cpp_function([check]{check();return x5_replay_generation();});
    py::reinterpret_borrow<py::module_>(loader).attr("bind_replay_maps")(
        py::reinterpret_borrow<py::module_>(module),std::move(generation),std::move(extract));
}
