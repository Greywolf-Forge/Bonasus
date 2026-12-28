//go:build bts319 && linux && amd64 && cgo


#include "world_bridge.hpp"

#include "save_output.hpp"
#include "save_input.hpp"
#include "replay.h"
#include "CvGameAI.h"
#include "CvPlayerAI.h"
#include "CvReplayInfo.h"
#include <cstdlib>
#include <limits>
#include <new>

namespace {
using ReplayDelete=void(*)(CvReplayInfo*);
using Replay=std::unique_ptr<CvReplayInfo,ReplayDelete>;
struct ReplayScan {
  const char *mod;
  std::vector<Replay> accepted;
};
struct ReplayBorrow {
  uintptr_t owner;
  unsigned char *pixels;
  bool read;
};
thread_local ReplayBorrow *current{};
thread_local uint64_t replay_generation{};
CvGame &game(const x5world::Session &s) {
  return s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
}



template <class T>
T allocator(const x5world::Session &s, const char *name, T process) {
  void *found = x5abi::lookup(s.module, name);
  if (found && x5abi::address_in_image(found, s.base))
    return s.get<T>(name);
  return process;
}
}
namespace {
void snapshot(const x5world::Session &s, const CvReplayInfo *info,
              const uint8_t *pixels, size_t count, x5_replay_summary *out) {
  auto *retained = s.get<const unsigned char *(*)(const CvReplayInfo *)>(
      "_ZNK12CvReplayInfo16getMinimapPixelsEv")(info);
  if (!retained || std::memcmp(retained, pixels, count) != 0)
    throw std::runtime_error(
        "original replay retained different minimap blocks");
  using Field = int (*)(const CvReplayInfo *);
  out->read = 1;
  out->width = s.get<Field>("_ZNK12CvReplayInfo11getMapWidthEv")(info);
  out->height = s.get<Field>("_ZNK12CvReplayInfo12getMapHeightEv")(info);
  out->first = s.get<Field>("_ZNK12CvReplayInfo14getInitialTurnEv")(info);
  out->last = s.get<Field>("_ZNK12CvReplayInfo12getFinalTurnEv")(info);
  out->players = s.get<Field>("_ZNK12CvReplayInfo13getNumPlayersEv")(info);
  out->active = s.get<Field>("_ZNK12CvReplayInfo15getActivePlayerEv")(info);
}
}
extern "C" int x5_replay_size(void *mod, void *base, int *size,
                              x5_failure *error) {
  return x5world::run(mod, base, error, [&](const x5world::Session &s) {
    *size = s.get<int (*)(const CvGlobals *, const char *)>(
        "_ZNK9CvGlobals12getDefineINTEPKc")(s.gc, "MINIMAP_RENDER_SIZE");
  });
}
extern "C" int x5_read_replay(void *mod, void *base, uintptr_t input,
                              const uint8_t *pixels, size_t count,
                              x5_replay_summary *out, void *scan, x5_failure *error) {
  return x5world::run(mod, base, error, [&](const x5world::Session &s) {
    auto ctor = s.get<void (*)(CvReplayInfo *)>("_ZN12CvReplayInfoC1Ev");
    const auto deallocate=allocator<void(*)(void*)>(s,"_ZdlPv",::operator delete);
    const auto destroy=s.get<ReplayDelete>("_ZN12CvReplayInfoD0Ev");
    auto memory=allocator<void*(*)(size_t)>(s,"_Znwm",::operator new)(sizeof(CvReplayInfo));
    if(!memory) throw std::bad_alloc();
    std::unique_ptr<void,decltype(deallocate)> unconstructed(memory,deallocate);
    auto *info=static_cast<CvReplayInfo*>(memory);
    ctor(info);unconstructed.release();
    Replay lifetime(info,destroy);
    x5save::Input wire(input);
    if (!s.get<bool (*)(CvReplayInfo *, FDataStreamBase &)>(
            "_ZN12CvReplayInfo4readER15FDataStreamBase")(info, wire)) {
      if(scan)return;
      throw std::runtime_error("original CvReplayInfo refused this archive");
    }
    snapshot(s, info, pixels, count, out);
    if(scan){
      auto &list=*static_cast<ReplayScan*>(scan);
      const char *stored=s.get<const char*(*)(const CvReplayInfo*)>("_ZNK12CvReplayInfo10getModNameEv")(info);
      if(stored && std::strcmp(stored,list.mod)==0)list.accepted.push_back(std::move(lifetime));
    }
  });
}
extern "C" int x5_hof_scan(uintptr_t host,void *list,const char*mod) {
  auto &result=*static_cast<std::vector<CvReplayInfo*>*>(list);
  if(!result.empty())throw std::runtime_error("native Hall of Fame reload requires a new archive owner");
  ReplayScan scan{mod?mod:"",{}};
  {
    x5abi::HostCallback callback;
    if(!x5_hof_collect(host,&scan))throw std::runtime_error("could not read the selected replay directory");
  }
  if(scan.accepted.size()>std::numeric_limits<int>::max())throw std::runtime_error("Hall of Fame count exceeds original ABI");
  result.reserve(scan.accepted.size());
  for(auto &item:scan.accepted)result.push_back(item.release());
  return static_cast<int>(result.size());
}
extern "C" uint64_t x5_replay_generation() { return replay_generation; }
extern "C" unsigned char *x5_replay_pixels(uintptr_t owner) {



  if (!current) return nullptr;
  if (current->owner != owner)
    throw std::runtime_error("replay minimap belongs to another SDK session");
  current->read = true;
  return current->pixels;
}
extern "C" int x5_replay_identity(void *mod, void *base, int requested,
                                  int *player, int *turn, x5_wide **text,
                                  size_t *length, x5_failure *error) {
  return x5world::run(mod, base, error, [&](const x5world::Session &s) {
    auto &g = game(s);
    int slot = requested;
    if (slot == NO_PLAYER)
      slot = s.get<PlayerTypes (*)(const CvGame *)>(
          "_ZNK6CvGame15getActivePlayerEv")(&g);
    *player = slot;
    if (slot == NO_PLAYER)
      return;
    if (slot < 0 || slot >= s.get<int (*)(CvGlobals *)>(
                                "_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc))
      throw std::runtime_error("replay player outside the active SDK");
    auto &p = s.get<CvPlayerAI &(*)(PlayerTypes)>(
        "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(slot));
    const auto *name = s.get<const wchar_t *(*)(const CvPlayer *, unsigned)>(
        "_ZNK8CvPlayer7getNameEj")(&p, 0);
    if (!name)
      throw std::runtime_error("SDK replay player name unavailable");
    *turn = s.get<int (*)(const CvGame *)>("_ZN6CvGame11getGameTurnEv")(&g);
    *length = std::wcslen(name);
    auto *owned =
        static_cast<x5_wide *>(std::malloc((*length + 1) * sizeof(x5_wide)));
    if (!owned)
      throw std::bad_alloc();
    std::memcpy(owned, name, (*length + 1) * sizeof(x5_wide));
    *text = owned;
  });
}
extern "C" int x5_write_replay(void *mod, void *base, uintptr_t owner,
                               uintptr_t sink, int player, uint8_t *pixels,
                               size_t count, x5_replay_summary *out,
                               x5_failure *error) {
  return x5world::run(mod, base, error, [&](const x5world::Session &s) {
    int n = s.get<int (*)(const CvGlobals *, const char *)>(
        "_ZNK9CvGlobals12getDefineINTEPKc")(s.gc, "MINIMAP_RENDER_SIZE");

    if (n <= 0 || n > std::numeric_limits<int>::max() / n || n % 4 ||
        size_t(n * n / 2) != count || !pixels || current)
      throw std::runtime_error(
          "incompatible SDK replay BC1 extent or recursive replay output");
    ReplayBorrow borrow{owner, pixels, false};
    struct Reset {
      ~Reset() { current = nullptr; }
    } reset;
    current = &borrow;
    auto &g = game(s);
    x5save::Output stream(sink);
    if (replay_generation == UINT64_MAX) throw std::runtime_error("replay generation exhausted");
    ++replay_generation;
    s.get<void (*)(CvGame *, FDataStreamBase &, PlayerTypes)>(
        "_ZN6CvGame11writeReplayER15FDataStreamBase11PlayerTypes")(
        &g, stream, PlayerTypes(player));
    auto *info = s.get<CvReplayInfo *(*)(const CvGame *)>(
        "_ZNK6CvGame13getReplayInfoEv")(&g);
    if (!borrow.read || !info)
      throw std::runtime_error("original replay did not retain its image");
    snapshot(s, info, pixels, count, out);
  });
}
