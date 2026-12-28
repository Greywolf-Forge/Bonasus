package cvrandom

type Random uint32

func (r *Random) Draw(upper uint16) uint16 {
	*r = *r*1103515245 + 12345
	return uint16((uint32(*r) >> 16) * uint32(upper) >> 16)
}
