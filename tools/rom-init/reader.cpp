// SPDX-License-Identifier: MIT


#include "CvGameCoreDLL.h"
#include "CvGlobals.h"
#include "CvDLLUtilityIFaceBase.h"
#include "CvTaggedSaveFormatWrapper.h"
#ifndef X5_SDK_RANGE
#include "rom_asset_reader_contract.h"
#include "rom_platform_contract.h"
#endif
#include "stream.hpp"
#include "environment.hpp"
#include "tagged_calls.hpp"
#include <cstdio>
#include <cstdlib>
#include <malloc.h>
#include <map>
#include <memory>
#include <stdexcept>
#include <vector>
#include "init-only.inc"

static void check(bool ok, const char *message) {
  if (!ok)
    throw std::runtime_error(message);
}

class Input final : public x5abi::Stream {
  std::vector<unsigned char> data;
  unsigned offset{};
  void unsupported() override {
    throw std::runtime_error("unsupported stream operation");
  }
  void transfer(void *dst, size_t n, bool output, bool) override {
    check(!output && n <= data.size() - offset && (!n || dst),
          "invalid InitCore transfer");
    if (n)
      std::memcpy(dst, data.data() + offset, n);
    offset += n;
  }

public:
  using x5abi::Stream::Read;
  Input() {
    unsigned n;
    check(fread(&n, 4, 1, stdin) == 1 && n && n <= (256u << 20),
          "invalid InitCore length");
    data.resize(n);
    check(fread(data.data(), 1, n, stdin) == n, "short InitCore");
  }
  size_t remaining() const { return data.size() - offset; }


  void verifyArray(unsigned begin, unsigned count, unsigned stride) const {
    size_t bytes = size_t(count) * stride;
    check(offset >= begin && offset - begin >= bytes + 4, "short tagged array");
    unsigned stored;
    std::memcpy(&stored, data.data() + offset - bytes - 4, 4);
    check(stored == count, "tagged array length mismatch");
    if (stride == 1)
      for (size_t i = offset - bytes; i < offset; ++i)
        check(data[i] <= 1, "invalid victory flag");
  }


  unsigned word(size_t pos) const {
    unsigned v;
    check(pos <= data.size() && data.size() - pos >= 4, "short option header");
    std::memcpy(&v, data.data() + pos, 4);
    return v;
  }
  std::string field(unsigned type, unsigned bytes) const {
    check(remaining() >= 17 && word(offset) == unsigned(-1) &&
              word(offset + 8) == type,
          "missing option declaration");
    unsigned n = data[offset + 12];
    check(remaining() >= 17 + n + bytes &&
              word(offset + 4) == word(offset + 13 + n),
          "short or mismatched option record");
    return std::string(
        reinterpret_cast<const char *>(data.data() + offset + 13), n);
  }
  unsigned payload(const std::string &key, unsigned type,
                   unsigned bytes) const {
    check(field(type, bytes) == key, "unexpected setup field");
    return offset + 17 + key.size();
  }
  void flags(unsigned pos, unsigned count) const {
    for (unsigned i = 0; i < count; i++)
      check(data[pos + i] <= 1, "invalid option flag");
  }
  bool atObjectEnd() const {

    return remaining() == 6 && word(offset) == unsigned(-2) &&
           data[offset + 4] == 0 && data[offset + 5] == 0;
  }
  unsigned GetPosition() const override { return offset; }
  unsigned ReadString(std::string &value) override {
    unsigned n;
    Read(&n);
    check(n <= data.size() - offset, "short narrow field");
    value.assign(reinterpret_cast<const char *>(data.data() + offset), n);
    offset += n;
    return n;
  }
  unsigned ReadString(std::wstring &value) override {
    unsigned n;
    Read(&n);
    check(n <= (data.size() - offset) / 2, "short UTF-16 field");
    value.resize(n);
    for (auto &c : value) {
      uint16_t w;
      transfer(&w, 2, false, false);
      c = w;
    }
    return n;
  }
  unsigned ReadString(int count, std::string values[]) override {
    unsigned start = offset;
    for (int i = 0; i < count; ++i)
      ReadString(values[i]);
    return offset - start;
  }
  unsigned ReadString(int count, std::wstring values[]) override {
    unsigned start = offset;
    for (int i = 0; i < count; ++i)
      ReadString(values[i]);
    return offset - start;
  }
#define LONG_SLOTS(T)                                                          \
  void Read(T *) override { unsupported(); }                                   \
  void Read(int, T *) override { unsupported(); }                              \
  void Write(T) override { unsupported(); }                                    \
  void Write(int, const T *) override { unsupported(); }
  LONG_SLOTS(long)
  LONG_SLOTS(unsigned long)
};

#ifndef X5_SDK_RANGE
static int readAsset(void *owner, const char *path, uint32_t n, uint64_t limit,
                     void *context, CvRomCopyAssetV1 copy) noexcept {
  if (!owner || !path || !n || !copy || !context || n > (1u << 20))
    return -1;
  for (uint32_t i = 0; i < n; ++i)
    if (path[i] < 32 || path[i] > 126)
      return -1;
  if (printf("?%.*s\n", int(n), path) < 0 || fflush(stdout))
    return -1;
  int64_t size;
  if (fread(&size, 8, 1, stdin) != 1)
    return -1;
  if (size == -1)
    return 0;
  if (size < 0 || uint64_t(size) > limit)
    return -1;
  try {
    std::vector<uint8_t> bytes(size);
    if (fread(bytes.data(), 1, size, stdin) != size)
      return -1;
    return copy(context, bytes.data(), size) == 1 ? 1 : -1;
  } catch (...) {
    return -1;
  }
}

#endif

extern "C" int x5_tagged_init_v1(void *module, void *base, const char *assets,
                                 const char *cache) try {
  Input in;
  InitOnlyUtility utility;
  x5abi::SDKScope scope;
  using x5abi::image_export;
  using x5abi::sdk_symbol;
  auto &globals = *static_cast<cvInternalGlobals **>(image_export(module, base, "gGlobals"));
#ifdef X5_SDK_RANGE
  const char* utilitySlot = "gDLL";
#else
  const char* utilitySlot = "g_DLL";
#endif
  auto &dll = *static_cast<CvDLLUtilityIFaceBase **>(image_export(module, base, utilitySlot));
  auto proxy = sdk_symbol<CvGlobals *>(module, base, "gGlobalsProxy");
  auto attach = sdk_symbol<void (*)(CvGlobals *, CvDLLUtilityIFaceBase *)>(
      module, base, "_ZN9CvGlobals11setDLLIFaceEP21CvDLLUtilityIFaceBase");
  auto registerType = sdk_symbol<void (*)(cvInternalGlobals *, const char *, int)>(
      module, base, "_ZN17cvInternalGlobals21setInfoTypeFromStringEPKci");
  check(!globals && !dll, "already attached");
  attach(proxy, &utility);
  check(globals && dll == &utility, "incomplete attach");
#ifndef X5_SDK_RANGE
  CvRomPlatformV1 platform{
      1, sizeof(CvRomPlatformV1), 0, 0, assets, cache, nullptr, nullptr};
  CvRomAssetReaderV1 reader{
      1, sizeof(CvRomAssetReaderV1), 1, 0, &utility, readAsset};
  check(sdk_symbol<CvRomBindPlatformV1>(module, base, "cv_rom_bind_platform_v1")(&platform) == 1, "platform bind");
  check(sdk_symbol<CvRomBindAssetReaderV1>(module, base, "cv_rom_bind_asset_reader_v1")(&reader) == 1, "asset reader bind");
#endif

  auto registry = [&](const std::string &prefix) {
    unsigned budget = 16u << 20, count;
    check(fread(&count, 4, 1, stdin) == 1 && count && count <= budget / 5,
          "missing XML registry");
    std::map<std::string, unsigned> types;
    for (unsigned i = 0; i < count; i++) {
      unsigned n;
      check(fread(&n, 4, 1, stdin) == 1 && n && n <= budget,
            "invalid XML type length");
      budget -= n;
      std::string name(n, ' ');
      check(fread(name.data(), 1, n, stdin) == n && name.find(prefix) == 0 &&
                name.find(char(0)) == std::string::npos &&
                types.emplace(name, i).second,
            "invalid XML type");
      registerType(globals, name.c_str(), i);
    }
    return types;
  };
  auto speeds = registry("GAMESPEED_").size();
  auto gameTypes = registry("GAMEOPTION_");
  auto mpCount = registry("MPOPTION_").size();
  auto civCount = registry("CIVILIZATION_").size();
  auto leaderCount = registry("LEADER_").size();
  unsigned flags;
  in.Read(&flags);
  check(flags == 66, "unexpected tagged flags");
  TaggedCalls tags(module, base);
  tags.reset(true);
  tags.AttachToStream(&in);
  int h = 0, s = -1;
  tags.ReadStartObject("CvInitCore::read", h, s);
  unsigned start = in.GetPosition();
  int names = 0;
  for (int i = 0; i < NUM_REMAPPED_TYPES; i++)
    names += tags.getNumClassEnumValues(static_cast<RemappedClassType>(i));
  auto scalar = [&](const char *key, auto &out) {
    int hint = 0, seq = -1;
    tags.Read(key, hint, seq, &out);
  };
  int rev = -1, count = -1, type = -1;
  unsigned checksum = 0;
#ifdef X5_SDK_RANGE
  scalar("CvInitCore::SAVE_FORMAT_VERSION", rev);
  check(rev == SAVE_FORMAT_VERSION, "unsupported SDK save format version");
  scalar("CvInitCore::m_uiSavegameAssetCheckSum", checksum);
  count = 0;
#else
  scalar("CvInitCore::m_svnRev", rev);
  scalar("CvInitCore::m_uiSavegameAssetCheckSum", checksum);
  scalar("CvInitCore::numModControlVectors", count);
  check(count >= 0 && count <= 65536 && rev >= 0, "invalid module metadata");
  for (int i = 0; i < count; i++) {
    int hint = 0, seq = -1;
    std::string value;
    tags.ReadString("CvInitCore::ModControlVector", hint, seq, value);
  }
#endif
  scalar("CvInitCore::m_eType", type);
  auto wide = [&](const char *key) {
    int hint = 0, seq = -1;
    std::wstring v;
    tags.ReadString(key, hint, seq, v);
    return v;
  };
  wide("CvInitCore::m_szGameName");
  wide("CvInitCore::m_szGamePassword");
  wide("CvInitCore::m_szAdminPassword");
  auto map = wide("CvInitCore::m_szMapScriptName");
  bool wb = false;
  scalar("CvInitCore::m_bWBMapNoPlayers", wb);
  int world = -1, climate = -1, sea = -1, era = -1;
  scalar("CvInitCore::m_eWorldSize", world);
  scalar("CvInitCore::m_eClimate", climate);
  scalar("CvInitCore::m_eSeaLevel", sea);
  scalar("CvInitCore::m_eEra", era);
  int speed = -1, timer = -1, calendar = -1, custom = -1, hidden = -1,
      victories = -1;
  int speedHint = 0, speedSeq = -1;
  tags.ReadClassEnum("CvInitCore::m_eGameSpeed", speedHint, speedSeq,
                     REMAPPED_CLASS_TYPE_GAMESPEEDS, &speed, true);
  check(speed >= 0 && unsigned(speed) < speeds, "unresolved GameSpeed");
  scalar("CvInitCore::m_eTurnTimer", timer);
  scalar("CvInitCore::m_eCalendar", calendar);
  scalar("CvInitCore::m_iNumCustomMapOptions", custom);
  scalar("CvInitCore::m_iNumHiddenCustomMapOptions", hidden);
  check(custom >= 0 && hidden >= 0 && hidden <= custom &&
            unsigned(custom) <= in.remaining() / 4,
        "invalid option count");
  std::vector<int> options(custom);
  int optionHint = 0, optionSeq = -1;
  unsigned optionStart = in.GetPosition();
  tags.Read("CvInitCore::m_aeCustomMapOptions", optionHint, optionSeq, custom,
            options.data());
  in.verifyArray(optionStart, custom, 4);
  scalar("CvInitCore::m_iNumVictories", victories);
  check(victories >= 0 && unsigned(victories) <= in.remaining(),
        "invalid victory count");
  if (victories) {
    std::unique_ptr<bool[]> enabled(new bool[victories]());
    int victoryHint = 0, victorySeq = -1;
    unsigned victoryStart = in.GetPosition();
    tags.Read("CvInitCore::m_abVictories", victoryHint, victorySeq, victories,
              enabled.get());
    in.verifyArray(victoryStart, victories, 1);
  }
  auto integer = [&](const char *key) {
    unsigned end = in.payload(key, SAVE_VALUE_TYPE_INT, 4) + 4;
    int value = 0;
    scalar(key, value);
    check(in.GetPosition() == end, "unread setup integer");
    return value;
  };
  auto flag = [&](const std::string &key) {
    unsigned pos = in.payload(key, SAVE_VALUE_TYPE_BOOL, 1);
    in.flags(pos, 1);
    bool value = false;
    scalar(key.c_str(), value);
    check(in.GetPosition() == pos + 1, "unread option");
    return value;
  };
  auto classBits = [&](const char* key, RemappedClassType cls, unsigned count) {
    unsigned pos =
        in.payload(key, SAVE_VALUE_TYPE_CLASS_BOOL_ARRAY, 8 + count);
    check(in.word(pos) == unsigned(cls) && in.word(pos + 4) == count &&
              tags.getNumClassEnumValues(cls) == int(count),
          "invalid class option table");
    in.flags(pos + 8, count);
    std::string bits(count, '0');
    for (unsigned i = 0; i < count; ++i) {
      int id = tags.getNewClassEnumValue(cls, i, true);
      check(id >= 0 && unsigned(id) < count && bits[id] == '0',
            "unresolved class option");
      bits[id] = '1';
    }
    std::unique_ptr<bool[]> values(new bool[count]());
    int hint = 0, seq = -1;
    tags.ReadClassArray(key, hint, seq, cls, count, values.get());
    check(in.GetPosition() == pos + 8 + count, "unread class options");
    for (unsigned i = 0; i < count; i++)
      bits[i] = values[i] ? '1' : '0';
    return bits;
  };
#ifdef X5_SDK_RANGE
  int savedCount = integer("CvInitCore::GC.getNumGameOptionInfos()");
  check(savedCount > 0 && unsigned(savedCount) == gameTypes.size(),
        "game option count differs from mounted XML");
  auto gameBits = classBits("CvInitCore::m_abOptions", REMAPPED_CLASS_TYPE_GAMEOPTIONS, savedCount);
#else
  int savedCount = integer("CvInitCore::NUM_GAMEOPTION_TYPES");
  check(savedCount > 0 && unsigned(savedCount) == gameTypes.size(),
        "game option count differs from mounted XML");
  int optionVersion = integer("CvInitCore::iGameOptionsSaveFormat");
  check(optionVersion >= 1 && optionVersion <= x5_named_option_version,
        "unsupported named game option format");


  std::string gameBits(savedCount, '0');
  const std::string prefix = "CvInitCore::";
  while (!gameTypes.empty()) {
    auto key = in.field(SAVE_VALUE_TYPE_BOOL, 1);
    check(key.find(prefix) == 0, "missing game option");
    auto it = gameTypes.find(key.substr(prefix.size()));
    check(it != gameTypes.end(), "unknown or repeated game option");
    if (flag(key))
      gameBits[it->second] = '1';
    gameTypes.erase(it);
  }
#endif
  auto mpBits = classBits("CvInitCore::m_abMPOptions", REMAPPED_CLASS_TYPE_MPOPTIONS, mpCount);
  bool stats = flag("CvInitCore::m_bStatReporting");
  int turn = integer("CvInitCore::m_iGameTurn");
  int maxTurns = integer("CvInitCore::m_iMaxTurns");
  int pitboss = integer("CvInitCore::m_iPitbossTurnTime");
  int score = integer("CvInitCore::m_iTargetScore");
  int elimination = integer("CvInitCore::m_iMaxCityElimination");
  int points = integer("CvInitCore::m_iNumAdvancedStartPoints");
  const unsigned slots = MAX_PLAYERS;
  auto arrayPos = [&](const char *key, unsigned type, unsigned stride) {
    auto start = in.payload(key, type, 4 + stride * slots);
    check(in.word(start) == slots, "incompatible player slot count");
    return start + 4;
  };

  auto strings = [&](const char *key, bool wide) {
    unsigned start = arrayPos(
        key,
        wide ? SAVE_VALUE_TYPE_WSTRING_ARRAY : SAVE_VALUE_TYPE_STRING_ARRAY, 4);
    int hint = 0, seq = -1;
    if (wide) {
      std::vector<std::wstring> values(slots);
      tags.ReadString(key, hint, seq, slots, values.data());
    } else {
      std::vector<std::string> values(slots);
      tags.ReadString(key, hint, seq, slots, values.data());
    }
    check(in.GetPosition() >= start + 4 * slots, "unread player strings");
  };
  auto booleans = [&](const char *key) {
    auto pos = arrayPos(key, SAVE_VALUE_TYPE_BOOL_ARRAY, 1);
    in.flags(pos, slots);
    int hint = 0, seq = -1;
    std::unique_ptr<bool[]> values(new bool[slots]());
    tags.Read(key, hint, seq, slots, values.get());
    check(in.GetPosition() == pos + slots, "unread player flags");
    return values;
  };
  auto classes = [&](const char *key, RemappedClassType cls, unsigned size) {
    auto pos = in.payload(key, SAVE_VALUE_TYPE_CLASS_ENUM_ARRAY, 8 + 4 * slots);
    check(in.word(pos) == unsigned(cls) && in.word(pos + 4) == slots,
          "invalid player class header");
    int count = tags.getNumClassEnumValues(cls);
    for (unsigned i = 0; i < slots; i++) {
      unsigned id = in.word(pos + 8 + 4 * i);
      check(id == unsigned(-1) || (count > 0 && id < unsigned(count)),
            "invalid saved class index");
    }
    int hint = 0, seq = -1;
    std::vector<int> values(slots, -1);
    tags.ReadClassEnumArray(key, hint, seq, cls, slots, values.data(), true);
    check(in.GetPosition() == pos + 8 + 4 * slots, "unread player classes");
    for (unsigned i = 0; i < slots; i++) {
      bool absent = in.word(pos + 8 + 4 * i) == unsigned(-1);
      check(absent ? values[i] == -1 : unsigned(values[i]) < size,
            "unresolved player class");
    }
    return values;
  };
  auto integers = [&](const char *key) {
    auto pos = arrayPos(key, SAVE_VALUE_TYPE_INT_ARRAY, 4);
    int hint = 0, seq = -1;
    std::vector<int> values(slots);
    tags.Read(key, hint, seq, slots, values.data());
    check(in.GetPosition() == pos + 4 * slots, "unread player integers");
    return values;
  };
  strings("CvInitCore::m_aszLeaderName", true);
  strings("CvInitCore::m_aszCivDescription", true);
  strings("CvInitCore::m_aszCivShortDesc", true);
  strings("CvInitCore::m_aszCivAdjective", true);
  strings("CvInitCore::m_aszCivPassword", true);
  strings("CvInitCore::m_aszEmail", false);
  strings("CvInitCore::m_aszSmtpHost", false);
  booleans("CvInitCore::m_abWhiteFlag");
  strings("CvInitCore::m_aszFlagDecal", true);
  auto civ = classes("CvInitCore::m_aeCiv", REMAPPED_CLASS_TYPE_CIVILIZATIONS,
                     civCount);
  auto leader = classes("CvInitCore::m_aeLeader",
                        REMAPPED_CLASS_TYPE_LEADERHEADS, leaderCount);
  auto team = integers("CvInitCore::m_aeTeam");
  auto handicap = integers("CvInitCore::m_aeHandicap");
  auto color = integers("CvInitCore::m_aeColor");
  auto art = integers("CvInitCore::m_aeArtStyle");
  auto status = integers("CvInitCore::m_aeSlotStatus");
  auto claim = integers("CvInitCore::m_aeSlotClaim");
  auto playable = booleans("CvInitCore::m_abPlayableCiv");
  auto minor = booleans("CvInitCore::m_abMinorNationCiv");
#ifdef X5_SDK_RANGE


  for (unsigned i = MAX_PC_PLAYERS; i < slots; ++i) {
    if (status[i] == SS_MAX_SLOT_STATUS && !playable[i]) {
      status[i] = SS_CLOSED;
      if (claim[i] == NUM_SLOTCLAIMS)
        claim[i] = SLOTCLAIM_UNASSIGNED;
    }
  }
#endif
  check(in.atObjectEnd(), "unexpected InitCore trailer");
  tags.ReadEndObject();
  check(!in.remaining(), "incomplete InitCore");
  tags.reset(false);
  attach(proxy, nullptr);
  check(!globals && !dll, "incomplete detach");
  printf("!%u %d %d %d %u %d %d %d %d %d %d %d %u ", start, NUM_REMAPPED_TYPES,
         names, rev, checksum, count, type, wb, world, climate, sea, era,
         in.GetPosition());
  printf("%d %d %d %d %d %d ", speed, timer, calendar, custom, hidden,
         victories);
  printf("%s %s %d %d %d %d %d %d %d ", gameBits.c_str(), mpBits.c_str(), stats,
         turn, maxTurns, pitboss, score, elimination, points);
  for (auto c : map)
    printf("%04x", unsigned(c));
  printf(" %u", slots);
  for (unsigned i = 0; i < slots; i++)
    printf(" %d %d %d %d %d %d %d %d %d %d", civ[i], leader[i], team[i],
           handicap[i], color[i], art[i], status[i], claim[i], playable[i],
           minor[i]);
  check(puts("") >= 0 && fflush(stdout) == 0, "cannot send tagged setup");
  return 0;
} catch (const std::exception &e) {
  fprintf(stderr, "tagged reader: %s\n", e.what());
  return 1;
} catch (...) {
  fprintf(stderr, "tagged reader: unknown exception\n");
  return 1;
}
