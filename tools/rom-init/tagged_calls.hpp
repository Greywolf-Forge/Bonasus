// SPDX-License-Identifier: MIT
#pragma once
#include "sdk_symbol.hpp"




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
    call<void, const char *, int &, int &, Args...>(suffix, key, id, seq, args...);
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
    field("15ReadStartObjectEPKcRiS2_", key, id, seq);
  }
  void ReadEndObject() { call("13ReadEndObjectEv"); }
  int getNumClassEnumValues(Class cls) {
    return call<int>("21getNumClassEnumValuesE17RemappedClassType", cls);
  }
  int getNewClassEnumValue(Class cls, int index, bool missing) {
    return call<int>("20getNewClassEnumValueE17RemappedClassTypeib", cls, index, missing);
  }
  void Read(const char *key, int &id, int &seq, bool *v) {
    field("4ReadEPKcRiS2_Pb", key, id, seq, v);
  }
  void Read(const char *key, int &id, int &seq, int *v) {
    field("4ReadEPKcRiS2_Pi", key, id, seq, v);
  }
  void Read(const char *key, int &id, int &seq, unsigned *v) {
    field("4ReadEPKcRiS2_Pj", key, id, seq, v);
  }
  void Read(const char *key, int &id, int &seq, int n, int *v) {
    field("4ReadEPKcRiS2_iPi", key, id, seq, n, v);
  }
  void Read(const char *key, int &id, int &seq, int n, bool *v) {
    field("4ReadEPKcRiS2_iPbb", key, id, seq, n, v, false);
  }
  void ReadString(const char *key, int &id, int &seq, std::string &v) {
    field<std::string &>("10ReadStringEPKcRiS2_RNSt7__cxx1112basic_stringIcSt11char_traitsIcESaIcEEE",
                         key, id, seq, v);
  }
  void ReadString(const char *key, int &id, int &seq, std::wstring &v) {
    field<std::wstring &>("10ReadStringEPKcRiS2_RNSt7__cxx1112basic_stringIwSt11char_traitsIwESaIwEEE",
                          key, id, seq, v);
  }
  void ReadString(const char *key, int &id, int &seq, int n, std::string *v) {
    field("10ReadStringEPKcRiS2_iPNSt7__cxx1112basic_stringIcSt11char_traitsIcESaIcEEE",
          key, id, seq, n, v);
  }
  void ReadString(const char *key, int &id, int &seq, int n, std::wstring *v) {
    field("10ReadStringEPKcRiS2_iPNSt7__cxx1112basic_stringIwSt11char_traitsIwESaIwEEE",
          key, id, seq, n, v);
  }
  void ReadClassEnum(const char *key, int &id, int &seq, Class cls, int *v, bool missing) {
    field("13ReadClassEnumEPKcRiS2_17RemappedClassTypePib", key, id, seq, cls, v, missing);
  }
  void ReadClassEnumArray(const char *key, int &id, int &seq, Class cls, int n, int *v, bool missing) {
    field("18ReadClassEnumArrayEPKcRiS2_17RemappedClassTypeiPib", key, id, seq, cls, n, v, missing);
  }
  void ReadClassArray(const char *key, int &id, int &seq, Class cls, int n, bool *v) {
    field("14ReadClassArrayEPKcRiS2_17RemappedClassTypeiPbbb", key, id, seq, cls, n, v, false, false);
  }
};
