// SPDX-License-Identifier: MIT
#pragma once
#include <dlfcn.h>

namespace x5abi {


inline bool address_in_image(void *address, void *base) {
    if (!address || !base)
        return false;
#if defined(__GLIBC__) && defined(__USE_GNU)
# if __GLIBC_PREREQ(2, 35)


    using Lookup = decltype(&_dl_find_object);
    static const auto lookup = reinterpret_cast<Lookup>(
        dlvsym(RTLD_DEFAULT, "_dl_find_object", "GLIBC_2.35"));
    if (lookup) {
        struct dl_find_object object{}, origin{};
        return lookup(address, &object) == 0 && lookup(base, &origin) == 0 &&
               origin.dlfo_map_start == base && object.dlfo_link_map == origin.dlfo_link_map;
    }
# endif
#endif
    Dl_info info{};
    return dladdr(address, &info) && info.dli_fbase == base;
}
}
