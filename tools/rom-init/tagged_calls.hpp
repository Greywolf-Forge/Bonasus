// SPDX-License-Identifier: MIT
#pragma once
#include "sdk_symbol.hpp"




#ifdef X5_SDK_RANGE
#define X5_TAG_HINTS ""
#else
#define X5_TAG_HINTS "RiS2_"
#endif

class TaggedCalls {
  using Wrapper = CvTaggedSaveFormatWrapper;
  using Class = RemappedClassType;
  void *module, *base;
  Wrapper *self;

  void *entry(const char *suffix) const {
    auto name = std::string("_ZN25CvTaggedSaveFormatWrapper") + suffix;
    return x5abi::image_export(module, base, name.c_str());
  }
  template<class Result = void, class... Args>
  Result call(const char *suffix, Args... args) const {
    auto fn = reinterpret_cast<Result (*)(Wrapper *, Args...)>(entry(suffix));
    return fn(self, args...);
  }
  template<class... Args>
  void field(const char *suffix, const char *key, int &id, int &seq, Args... args) const {
#ifdef X5_SDK_RANGE
    call<void, const char *, Args...>(suffix, key, args...);
#else
    call<void, const char *, int &, int &, Args...>(suffix, key, id, seq, args...);
#endif
  }

public:
  TaggedCalls(void *handle, void *origin) : module(handle), base(origin) {
    auto get = reinterpret_cast<decltype(&Wrapper::getSaveFormatWrapper)>(
        entry("20getSaveFormatWrapperEv"));
    self = &get();
  }
  void reset(bool tagged) { call("5resetEb", tagged); }
  void AttachToStream(FDataStreamBase *in) { call("14AttachToStreamEP15FDataStreamBase", in); }
  void ReadStartObject(const char *key, int &id, int &seq) {
    field("15ReadStartObjectEPKc" X5_TAG_HINTS, key, id, seq);
  }
  void ReadEndObject() { call("13ReadEndObjectEv"); }
  int getNumClassEnumValues(Class cls) {
#ifdef X5_SDK_RANGE
    auto fn = reinterpret_cast<int (*)(const Wrapper*, Class)>(
        x5abi::image_export(module, base, "_ZNK25CvTaggedSaveFormatWrapper21getNumClassEnumValuesE17RemappedClassType"));
    return fn(self, cls);
#else
    return call<int>("21getNumClassEnumValuesE17RemappedClassType", cls);
#endif
  }
  int getNewClassEnumValue(Class cls, int index, bool missing) {
    return call<int>("20getNewClassEnumValueE17RemappedClassTypeib", cls, index, missing);
  }
  void Read(const char *key, int &id, int &seq, bool *v) {
    field("4ReadEPKc" X5_TAG_HINTS "Pb", key, id, seq, v);
  }
  void Read(const char *key, int &id, int &seq, int *v) {
    field("4ReadEPKc" X5_TAG_HINTS "Pi", key, id, seq, v);
  }
  void Read(const char *key, int &id, int &seq, unsigned *v) {
    field("4ReadEPKc" X5_TAG_HINTS "Pj", key, id, seq, v);
  }
  void Read(const char *key, int &id, int &seq, int n, int *v) {
#ifdef X5_SDK_RANGE
    field("4ReadEPKciPib", key, id, seq, n, v, false);
#else
    field("4ReadEPKc" X5_TAG_HINTS "iPi", key, id, seq, n, v);
#endif
  }
  void Read(const char *key, int &id, int &seq, int n, bool *v) {
    field("4ReadEPKc" X5_TAG_HINTS "iPbb", key, id, seq, n, v, false);
  }
  void ReadString(const char *key, int &id, int &seq, std::string &v) {
    field<std::string &>("10ReadStringEPKc" X5_TAG_HINTS "RNSt7__cxx1112basic_stringIcSt11char_traitsIcESaIcEEE",
                         key, id, seq, v);
  }
  void ReadString(const char *key, int &id, int &seq, std::wstring &v) {
    field<std::wstring &>("10ReadStringEPKc" X5_TAG_HINTS "RNSt7__cxx1112basic_stringIwSt11char_traitsIwESaIwEEE",
                          key, id, seq, v);
  }
  void ReadString(const char *key, int &id, int &seq, int n, std::string *v) {
    field("10ReadStringEPKc" X5_TAG_HINTS "iPNSt7__cxx1112basic_stringIcSt11char_traitsIcESaIcEEE",
          key, id, seq, n, v);
  }
  void ReadString(const char *key, int &id, int &seq, int n, std::wstring *v) {
    field("10ReadStringEPKc" X5_TAG_HINTS "iPNSt7__cxx1112basic_stringIwSt11char_traitsIwESaIwEEE",
          key, id, seq, n, v);
  }
  void ReadClassEnum(const char *key, int &id, int &seq, Class cls, int *v, bool missing) {
    field("13ReadClassEnumEPKc" X5_TAG_HINTS "17RemappedClassTypePib", key, id, seq, cls, v, missing);
  }
  void ReadClassEnumArray(const char *key, int &id, int &seq, Class cls, int n, int *v, bool missing) {
    field("18ReadClassEnumArrayEPKc" X5_TAG_HINTS "17RemappedClassTypeiPib", key, id, seq, cls, n, v, missing);
  }
  void ReadClassArray(const char *key, int &id, int &seq, Class cls, int n, bool *v) {
    field("14ReadClassArrayEPKc" X5_TAG_HINTS "17RemappedClassTypeiPbbb", key, id, seq, cls, n, v, false, false);
  }
};
#undef X5_TAG_HINTS
