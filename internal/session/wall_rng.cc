//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "CvRandom.h"
#include "wall_rng.h"
#include <memory>

namespace {
struct CityRandom {
  alignas(CvRandom) unsigned char storage[sizeof(CvRandom)];
  void (*destroy)(CvRandom *);
  unsigned short (*draw)(CvRandom *, unsigned short, const char *);
  CvRandom *object() { return reinterpret_cast<CvRandom *>(storage); }
};
}
extern "C" void *x5_city_rng_new(void *module, void *base, x5_failure *f) {
  CityRandom *result = nullptr;
  x5world::run(module, base, f, [&](const x5world::Session &s) {
    auto r = std::make_unique<CityRandom>();
    auto construct = s.get<void (*)(CvRandom *)>("_ZN8CvRandomC1Ev");
    r->destroy = s.get<void (*)(CvRandom *)>("_ZN8CvRandomD1Ev");
    r->draw =
        s.get<unsigned short (*)(CvRandom *, unsigned short, const char *)>(
            "_ZN8CvRandom3getEtPKc");
    construct(r->object());
    result = r.release();
  });
  return result;
}
extern "C" int x5_city_rng_draw(void *opaque, unsigned short bound,
                                unsigned short *out, x5_failure *f) {
  try {
    x5abi::SDKScope scope;
    if (!opaque || !out)
      throw std::runtime_error("missing city graphics random stream");
    auto *r = static_cast<CityRandom *>(opaque);
    *out = r->draw(r->object(), bound, nullptr);
    return 1;
  } catch (const std::exception &ex) {
    std::snprintf(f->text, sizeof(f->text), "%s", ex.what());
  } catch (...) {
    std::snprintf(f->text, sizeof(f->text),
                  "unknown SDK graphics random error");
  }
  return 0;
}
extern "C" void x5_city_rng_drop(void *opaque) {
  x5abi::SDKScope scope;
  std::unique_ptr<CityRandom> r(static_cast<CityRandom *>(opaque));
  if (r)
    r->destroy(r->object());
}
