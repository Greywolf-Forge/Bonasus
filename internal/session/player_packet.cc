//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "player_packet.h"

namespace {
template <class T>
T get(const x5world::Session &s, const CvInitCore &core, PlayerTypes id,
      const char *symbol) {
  return s.get<T (*)(const CvInitCore *, PlayerTypes)>(symbol)(&core, id);
}
template <class T>
void set(const x5world::Session &s, CvInitCore &core, PlayerTypes id,
         const char *symbol, T value) {
  s.get<void (*)(CvInitCore *, PlayerTypes, T)>(symbol)(&core, id, value);
}
template <class String, class Unit>
String take(const Unit *&data, size_t &left, size_t n) {
  if (n > left)
    throw std::runtime_error("invalid player packet string length");
  String value;
  if (n) {
    value.assign(reinterpret_cast<const typename String::value_type *>(data),
                 n);
    data += n;
    left -= n;
  }
  return value;
}
}

extern "C" int x5_player_packet_read_v1(void *mod, void *base, int32_t player,
                                        x5_player_fields_v1 *f,
                                        x5_player_view_v1 *view,
                                        x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto &c = s.core();
    const auto id = PlayerTypes(player);
    f->player = player;
    auto wide = [&](size_t k, const char *sym) {
      auto &v = get<const CvWString &>(s, c, id, sym);
      view->wide[k] = reinterpret_cast<const x5_wide *>(v.data());
      f->wide[k] = v.size();
    };
    auto narrow = [&](size_t k, const char *sym) {
      auto &v = get<const CvString &>(s, c, id, sym);
      view->narrow[k] = v.data();
      f->narrow[k] = v.size();
    };
    wide(0, "_ZNK10CvInitCore16getLeaderNameKeyE11PlayerTypes");
    wide(1, "_ZNK10CvInitCore20getCivDescriptionKeyE11PlayerTypes");
    wide(2, "_ZNK10CvInitCore18getCivShortDescKeyE11PlayerTypes");
    wide(3, "_ZNK10CvInitCore18getCivAdjectiveKeyE11PlayerTypes");
    wide(4, "_ZNK10CvInitCore14getCivPasswordE11PlayerTypes");
    narrow(0, "_ZNK10CvInitCore8getEmailE11PlayerTypes");
    narrow(1, "_ZNK10CvInitCore11getSmtpHostE11PlayerTypes");
    wide(5, "_ZNK10CvInitCore12getFlagDecalE11PlayerTypes");
    f->white =
        get<bool>(s, c, id, "_ZNK10CvInitCore12getWhiteFlagE11PlayerTypes");
    f->handicap = get<HandicapTypes>(
        s, c, id, "_ZNK10CvInitCore11getHandicapE11PlayerTypes");
    f->civ = get<CivilizationTypes>(s, c, id,
                                    "_ZNK10CvInitCore6getCivE11PlayerTypes");
    f->team =
        get<TeamTypes>(s, c, id, "_ZNK10CvInitCore7getTeamE11PlayerTypes");
    f->leader = get<LeaderHeadTypes>(
        s, c, id, "_ZNK10CvInitCore9getLeaderE11PlayerTypes");
    f->color = get<PlayerColorTypes>(s, c, id,
                                     "_ZNK10CvInitCore8getColorE11PlayerTypes");
    f->art_style = get<ArtStyleTypes>(
        s, c, id, "_ZNK10CvInitCore11getArtStyleE11PlayerTypes");
    f->claim = get<SlotClaim>(s, c, id,
                              "_ZNK10CvInitCore12getSlotClaimE11PlayerTypes");
    f->status = get<SlotStatus>(
        s, c, id, "_ZNK10CvInitCore13getSlotStatusE11PlayerTypes");
    f->playable =
        get<bool>(s, c, id, "_ZNK10CvInitCore14getPlayableCivE11PlayerTypes");
    f->minor = get<bool>(s, c, id,
                         "_ZNK10CvInitCore17getMinorNationCivE11PlayerTypes");
    f->ready = get<bool>(s, c, id, "_ZNK10CvInitCore8getReadyE11PlayerTypes");
    narrow(2, "_ZNK10CvInitCore14getPythonCheckE11PlayerTypes");
    narrow(3, "_ZNK10CvInitCore11getXMLCheckE11PlayerTypes");
  });
}

extern "C" int x5_player_packet_before_v1(void *mod, void *base, int32_t player,
                                          const x5_wide **resolved,
                                          size_t *length, int32_t *status,
                                          int32_t *closed, int32_t *score,
                                          x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto &c = s.core();
    auto id = PlayerTypes(player);
    auto &v =
        s.get<const CvWString &(*)(const CvInitCore *, PlayerTypes, unsigned)>(
            "_ZNK10CvInitCore13getLeaderNameE11PlayerTypesj")(&c, id, 0);
    *resolved = reinterpret_cast<const x5_wide *>(v.data());
    *length = v.size();
    *status = get<SlotStatus>(s, c, id,
                              "_ZNK10CvInitCore13getSlotStatusE11PlayerTypes");
    *closed = SS_CLOSED;
    *score = Score_DIRTY_BIT;
  });
}

extern "C" int x5_player_packet_write_v1(void *mod, void *base,
                                         const x5_player_fields_v1 *f,
                                         const x5_wide *w, size_t units,
                                         const char *b, size_t bytes,
                                         x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto &c = s.core();
    const auto id = PlayerTypes(f->player);
    auto wide = [&](size_t k) { return take<CvWString>(w, units, f->wide[k]); };
    auto narrow = [&](size_t k) {
      return take<CvString>(b, bytes, f->narrow[k]);
    };


    set<const CvWString &>(
        s, c, id, "_ZN10CvInitCore13setLeaderNameE11PlayerTypesRK9CvWString",
        wide(0));
    set<const CvWString &>(
        s, c, id,
        "_ZN10CvInitCore17setCivDescriptionE11PlayerTypesRK9CvWString",
        wide(1));
    set<const CvWString &>(
        s, c, id, "_ZN10CvInitCore15setCivShortDescE11PlayerTypesRK9CvWString",
        wide(2));
    set<const CvWString &>(
        s, c, id, "_ZN10CvInitCore15setCivAdjectiveE11PlayerTypesRK9CvWString",
        wide(3));
    s.get<void (*)(CvInitCore *, PlayerTypes, const CvWString &, bool)>(
        "_ZN10CvInitCore14setCivPasswordE11PlayerTypesRK9CvWStringb")(
        &c, id, wide(4), false);
    set<const CvString &>(s, c, id,
                          "_ZN10CvInitCore8setEmailE11PlayerTypesRK8CvString",
                          narrow(0));
    set<const CvString &>(
        s, c, id, "_ZN10CvInitCore11setSmtpHostE11PlayerTypesRK8CvString",
        narrow(1));
    set<const CvWString &>(
        s, c, id, "_ZN10CvInitCore12setFlagDecalE11PlayerTypesRK9CvWString",
        wide(5));
    set(s, c, id, "_ZN10CvInitCore12setWhiteFlagE11PlayerTypesb",
        bool(f->white));
    set(s, c, id, "_ZN10CvInitCore11setHandicapE11PlayerTypes13HandicapTypes",
        HandicapTypes(f->handicap));
    set(s, c, id, "_ZN10CvInitCore6setCivE11PlayerTypes17CivilizationTypes",
        CivilizationTypes(f->civ));
    set(s, c, id, "_ZN10CvInitCore7setTeamE11PlayerTypes9TeamTypes",
        TeamTypes(f->team));
    set(s, c, id, "_ZN10CvInitCore9setLeaderE11PlayerTypes15LeaderHeadTypes",
        LeaderHeadTypes(f->leader));
    set(s, c, id, "_ZN10CvInitCore8setColorE11PlayerTypes16PlayerColorTypes",
        PlayerColorTypes(f->color));
    set(s, c, id, "_ZN10CvInitCore11setArtStyleE11PlayerTypes13ArtStyleTypes",
        ArtStyleTypes(f->art_style));
    set(s, c, id, "_ZN10CvInitCore12setSlotClaimE11PlayerTypes9SlotClaim",
        SlotClaim(f->claim));
    set(s, c, id, "_ZN10CvInitCore13setSlotStatusE11PlayerTypes10SlotStatus",
        SlotStatus(f->status));
    set(s, c, id, "_ZN10CvInitCore14setPlayableCivE11PlayerTypesb",
        bool(f->playable));
    set(s, c, id, "_ZN10CvInitCore17setMinorNationCivE11PlayerTypesb",
        bool(f->minor));
    set(s, c, id, "_ZN10CvInitCore8setReadyE11PlayerTypesb", bool(f->ready));
    set<const CvString &>(
        s, c, id, "_ZN10CvInitCore14setPythonCheckE11PlayerTypesRK8CvString",
        narrow(2));
    set<const CvString &>(
        s, c, id, "_ZN10CvInitCore11setXMLCheckE11PlayerTypesRK8CvString",
        narrow(3));
    if (units || bytes)
      throw std::runtime_error("unclaimed player packet data");
  });
}
