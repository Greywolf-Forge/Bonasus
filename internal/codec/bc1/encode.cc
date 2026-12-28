//go:build cgo && linux && amd64

#include "upstream/ProcessDxtc.cpp"
#include "upstream/Dither.cpp"



extern "C" void x5_encode_bc1(const uint32_t *src,uint64_t *dst,int width,int height) {
    for (int y=0;y<height;y+=4) {
        CompressBc1(src,dst,uint32_t(width)/4,size_t(width));
        src+=size_t(width)*4;
        dst+=width/4;
    }
}
