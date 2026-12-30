#pragma once

#include <type_traits>
#include <limits>

namespace x5abi {


class Stream : public FDataStreamBase {
protected:
    virtual void unsupported() = 0;
    virtual void transfer(void *p, size_t bytes, bool writing, bool booleans) = 0;
    template<class T> void values(T *data,int count,int writing) {
        if (count<0 || (count && !data)) { unsupported(); return; }
        transfer(const_cast<typename std::remove_const<T>::type *>(data),size_t(count)*sizeof(T),writing,std::is_same_v<std::remove_const_t<T>,bool>);
    }
public:
    void Rewind() override {unsupported();}
    bool AtEnd() override {unsupported();return false;}
    void FastFwd() override {unsupported();}
    unsigned GetPosition() const override {const_cast<Stream*>(this)->unsupported();return 0;}
    void SetPosition(unsigned) override {unsupported();}
    void Truncate() override {unsupported();}
    void Flush() override {unsupported();}
    unsigned GetEOF() const override {const_cast<Stream*>(this)->unsupported();return 0;}
    unsigned GetSizeLeft() const override {const_cast<Stream*>(this)->unsupported();return 0;}
    void CopyToMem(void*) override {unsupported();}
#define X5_STRING(args) unsigned WriteString args override {unsupported();return 0;}
    X5_STRING((const wchar_t*)) X5_STRING((const char*))
    X5_STRING((const std::string&)) X5_STRING((const std::wstring&))
    X5_STRING((int,std::string[])) X5_STRING((int,std::wstring[]))
#undef X5_STRING
#define X5_STRING(args) unsigned ReadString args override {unsupported();return 0;}
    X5_STRING((char*)) X5_STRING((wchar_t*))
    X5_STRING((std::string&)) X5_STRING((std::wstring&))
    X5_STRING((int,std::string[])) X5_STRING((int,std::wstring[]))
#undef X5_STRING
    char *ReadString() override {unsupported();return nullptr;}
    wchar_t *ReadWideString() override {unsupported();return nullptr;}
#ifndef X5_STREAM_WRITE
#define X5_STREAM_WRITE Write
#endif
#define X5_NUMERIC(T) \
    void Read(T *p) override {values(p,1,0);} \
    void Read(int n,T p[]) override {values(p,n,0);} \
    void X5_STREAM_WRITE(T v) override {values(&v,1,1);} \
    void X5_STREAM_WRITE(int n,const T p[]) override {values(p,n,1);}
    X5_NUMERIC(char) X5_NUMERIC(unsigned char) X5_NUMERIC(bool)
    X5_NUMERIC(short) X5_NUMERIC(unsigned short)
    X5_NUMERIC(int) X5_NUMERIC(unsigned) X5_NUMERIC(float) X5_NUMERIC(double)
#undef X5_NUMERIC
#undef X5_STREAM_WRITE
#ifdef X5_AND1091

    template<class T> void longs(T *data, int count, bool writing) {
        using Wire = std::conditional_t<std::is_signed_v<T>, int32_t, uint32_t>;
        if (count < 0 || (count && !data)) { unsupported(); return; }
        for (int i=0; i<count; ++i) {
            Wire value{};
            if (writing) {
                if (data[i] < std::numeric_limits<Wire>::min() || data[i] > std::numeric_limits<Wire>::max()) {
                    unsupported(); return;
                }
                value = static_cast<Wire>(data[i]);
            }
            values(&value,1,writing);
            if (!writing) data[i] = value;
        }
    }
#define X5_LONG(T) \
    void Read(T *p) override {longs(p,1,false);} \
    void Read(int n,T p[]) override {longs(p,n,false);} \
    void Write(T v) override {longs(&v,1,true);} \
    void Write(int n,const T p[]) override {longs(const_cast<T*>(p),n,true);}
    X5_LONG(long) X5_LONG(unsigned long)
#undef X5_LONG
#endif
};
}
