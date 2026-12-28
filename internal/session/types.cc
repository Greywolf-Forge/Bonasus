//go:build bts319 && linux && amd64 && cgo

#include "types.h"
#include "xml_context.hpp"
#include "CvGameCoreDLL.h"
#include "CvDLLXMLIFaceBase.h"
#include "FVariableSystem.h"
#include "CvXMLLoadUtility.h"

#include <cstdio>
#include "../gamecore/sdk_symbol.hpp"
#include <memory>
#include <stdexcept>

namespace {
template<class T> T lookup(void *module, void *base, const char *name) {
    return x5abi::sdk_symbol<T>(module, base, name);
}
using List = CvString *&(*)(CvGlobals *);
using Count = int &(*)(CvGlobals *);

x5_sdk_strings borrow(CvGlobals *globals, List list, Count count) {
    auto *items = list(globals);
    int size = count(globals);
    if (size < 0 || (size != 0 && !items))
        throw std::runtime_error("inconsistent SDK global types array");
    return {items, size};
}
}

extern "C" int x5_load_global_types_v1(void *module, void *base, x5_global_types *out, x5_failure *error) {
    try {

        auto *gc = lookup<CvGlobals*>(module, base, "gGlobals");
        using Loader = CvXMLLoadUtility;
        auto ctor = lookup<void(*)(Loader*)>(module, base, "_ZN16CvXMLLoadUtilityC1Ev");
        auto dtor = lookup<void(*)(Loader*)>(module, base, "_ZN16CvXMLLoadUtilityD1Ev");
        auto load = lookup<bool(*)(Loader*)>(module, base, "_ZN16CvXMLLoadUtility14SetGlobalTypesEv");
        auto footsteps = lookup<List>(module, base, "_ZN9CvGlobals21getFootstepAudioTypesEv");
        auto tags = lookup<List>(module, base, "_ZN9CvGlobals20getFootstepAudioTagsEv");
        auto styles = lookup<List>(module, base, "_ZN9CvGlobals16getArtStyleTypesEv");
        auto flavors = lookup<List>(module, base, "_ZN9CvGlobals14getFlavorTypesEv");
        auto steps_count = lookup<Count>(module, base, "_ZN9CvGlobals24getNumFootstepAudioTypesEv");
        auto styles_count = lookup<Count>(module, base, "_ZN9CvGlobals19getNumArtStyleTypesEv");
        auto flavors_count = lookup<Count>(module, base, "_ZN9CvGlobals17getNumFlavorTypesEv");

        x5xml::ReadScope scope(x5xml::Contract::GlobalTypes);
        alignas(Loader) unsigned char storage[sizeof(Loader)];
        auto *loader = reinterpret_cast<Loader*>(storage);
        ctor(loader);
        std::unique_ptr<Loader, decltype(dtor)> owned(loader, dtor);
        if (!load(loader)) throw std::runtime_error("SetGlobalTypes failed");
        owned.reset();
        scope.check();
        *out = {borrow(gc, footsteps, steps_count), borrow(gc, tags, steps_count),
                borrow(gc, styles, styles_count), borrow(gc, flavors, flavors_count)};
        return 1;
    } catch (const std::exception& e) { std::snprintf(error->text, sizeof(error->text), "%s", e.what()); }
      catch (...) { std::snprintf(error->text, sizeof(error->text), "unexpected SDK global types failure"); }
    return 0;
}
extern "C" int x5_sdk_string_view_v1(x5_sdk_strings list, int32_t index, const char **bytes, size_t *size) {
    if (!list.items || index < 0 || index >= list.count) return 0;
    auto &value = static_cast<const CvString*>(list.items)[index];
    *bytes = value.data();
    *size = value.size();
    return 1;
}

extern "C" x5_enum_capacity x5_enum_capacity_v1() {
    return {NUM_FUNC_TYPES, NUM_CONTACT_TYPES, NUM_DIPLOMACYPOWER_TYPES, NUM_AUTOMATE_TYPES, NUM_DIRECTION_TYPES};
}


extern "C" int x5_global_types_unowned_v1(void *module, void *base, x5_failure *error) {
    try {
        x5abi::SDKScope driver;
        auto *gc = lookup<CvGlobals*>(module, base, "gGlobals");

        for (const char *name : {
            "_ZN9CvGlobals25getAnimationOperatorTypesEv", "_ZN9CvGlobals16getFunctionTypesEv",
            "_ZN9CvGlobals14getFlavorTypesEv", "_ZN9CvGlobals16getArtStyleTypesEv",
            "_ZN9CvGlobals16getCitySizeTypesEv", "_ZN9CvGlobals15getContactTypesEv",
            "_ZN9CvGlobals22getDiplomacyPowerTypesEv", "_ZN9CvGlobals16getAutomateTypesEv",
            "_ZN9CvGlobals17getDirectionTypesEv", "_ZN9CvGlobals21getFootstepAudioTypesEv",
            "_ZN9CvGlobals20getFootstepAudioTagsEv"
        }) {
            if (lookup<List>(module, base, name)(gc))
                throw std::runtime_error(name);
        }
        return 1;
    } catch (const std::exception& e) { std::snprintf(error->text, sizeof(error->text), "%s", e.what()); }
      catch (...) { std::snprintf(error->text, sizeof(error->text), "unexpected SDK array ownership failure"); }
    return 0;
}
