//go:build amd64 && cgo

package minimap

/*

static float phase(float t) {
    unsigned short saved, gui = 0x007f;
    const float four=4, seven=.7f, three=.3f, two=.2f;
    float weight, factor;
    __asm__ volatile("fnstcw %0" : "=m"(saved));
    __asm__ volatile("fldcw %0" :: "m"(gui));
    __asm__ volatile("flds %1; fmuls %2; fsin; fabs; fmuls %3; fadds %4; fstps %0"
        : "=m"(weight) : "m"(t),"m"(four),"m"(seven),"m"(three) : "st");
    __asm__ volatile("fld1; fsubs %1; fmuls %2; fadds %1; fstps %0"
        : "=m"(factor) : "m"(weight),"m"(two) : "st");
    __asm__ volatile("fldcw %0" :: "m"(saved));
    return factor;
}
*/
import "C"

func flashFactor(elapsed float32) float32 { return float32(C.phase(C.float(elapsed))) }
