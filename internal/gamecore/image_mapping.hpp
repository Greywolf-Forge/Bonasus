// SPDX-License-Identifier: MIT
#pragma once
#include "image.hpp"
#ifndef _WIN32
#include "abi.h"
#include <cstdio>
#include <dlfcn.h>
#include <fcntl.h>
#include <fstream>
#include <limits.h>
#include <memory>
#include <stdexcept>
#include <string>
#include <sys/stat.h>
#include <unistd.h>

namespace {
struct ForeignImage final : std::runtime_error {
    ForeignImage() : std::runtime_error("mapped SDK export has a foreign file identity") {}
};
struct CloseImage {
    void operator()(void *image) const noexcept { dlclose(image); }
};
using HeldImage = std::unique_ptr<void, CloseImage>;
x5_mapping mapping_for(void *address, int fd) {
    struct stat st{};
    if (fstat(fd,&st)) throw std::runtime_error("cannot stat pinned descriptor");
    uintptr_t pc = reinterpret_cast<uintptr_t>(address);
    std::ifstream maps("/proc/self/maps");
    for (std::string line; std::getline(maps,line);) {
        unsigned long begin,end,inode;
        unsigned major_id,minor_id;
        char perms[5]{};
        if (std::sscanf(line.c_str(),"%lx-%lx %4s %*s %x:%x %lu",
                &begin,&end,perms,&major_id,&minor_id,&inode) != 6) continue;
        if (pc < begin || pc >= end) continue;



        char key[96], target[PATH_MAX+1];
        std::snprintf(key,sizeof(key),"/proc/self/map_files/%lx-%lx",begin,end);
        ssize_t length=readlink(key,target,PATH_MAX);
        if (length<=0 || length>=PATH_MAX) throw std::runtime_error("cannot identify mapped SDK pathname");
        target[length]='\0';
        struct stat actual{};
        if (perms[2]!='x' || inode!=st.st_ino || stat(target,&actual)!=0 ||
            actual.st_dev!=st.st_dev || actual.st_ino!=st.st_ino)
            throw ForeignImage();
        return {major_id,minor_id,inode};
    }
    throw std::runtime_error("SDK export missing from process mappings");
}



void *open_pinned_image(int fd, const char *entry) {
    struct Alias {
        int value = -1;
        ~Alias() { if (value >= 0) close(value); }
    } alias;
    for (;;) {
        const int candidate = alias.value < 0 ? fd : alias.value;
        const auto path = std::string("/proc/self/fd/") + std::to_string(candidate);
        void *resident = dlopen(path.c_str(), RTLD_NOW | RTLD_LOCAL | RTLD_NOLOAD);
        if (!resident) {
            void *handle = dlopen(path.c_str(), RTLD_NOW | RTLD_LOCAL);
            if (!handle) throw std::runtime_error(dlerror());
            return handle;
        }
        HeldImage held(resident);
        void *marker = dlsym(resident, entry);
        if (marker) {
            try {
                mapping_for(marker, fd);
                return held.release();
            } catch (const ForeignImage &) {

            }
        }
        if (candidate == INT_MAX) throw std::runtime_error("no available SDK descriptor alias");
        const int next = fcntl(fd, F_DUPFD_CLOEXEC, candidate + 1);
        if (next < 0) throw std::runtime_error("cannot allocate another pinned SDK descriptor");
        if (alias.value >= 0) close(alias.value);
        alias.value = next;
    }
}
}
#endif
