//go:build bts319 && linux && amd64 && cgo

#include "globe_options.h"
#include "world_bridge.hpp"
#include "CvGameTextMgr.h"

extern "C" int x5_globe_option_name_v1(void *module, void *base, int type,
                                       int option, uintptr_t sink,
                                       x5_failure *failure) {
  return x5world::run(module, base, failure, [&](const x5world::Session &s) {
    auto &manager =
        s.get<CvGameTextMgr &(*)()>("_ZN13CvGameTextMgr11GetInstanceEv")();
    CvWString label;
    using Read = void (*)(CvGameTextMgr *, GlobeLayerTypes, int, CvWString &);
    s.get<Read>(
        "_ZN13CvGameTextMgr17getGlobeLayerNameE15GlobeLayerTypesiR9CvWString")(
        &manager, static_cast<GlobeLayerTypes>(type), option, label);
    x5abi::HostCallback host;
    x5_globe_option_text(sink, reinterpret_cast<x5_wide *>(label.data()),
                         label.size());
  });
}
