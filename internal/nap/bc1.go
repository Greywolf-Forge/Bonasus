package nap

import "bonasusx5/internal/codec/bc"

func DecodeBC1(w, h uint32, levels int, blocks []byte) ([]byte, error) {
	return bc.DecodeBC1(w, h, levels, blocks)
}

func rgb565(v uint16) [4]byte {
	r, g, b := byte(v>>11), byte((v>>5)&63), byte(v&31)
	return [4]byte{r<<3 | r>>2, g<<2 | g>>4, b<<3 | b>>2, 255}
}
