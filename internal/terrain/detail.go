package terrain

import "errors"

func (s *Surface) WithDetailGeometry(verticesX, verticesY int) (*Surface, error) {
	if verticesX < 2 || verticesY < 2 || (verticesX-1)%16 != 0 || (verticesY-1)%16 != 0 {
		return nil, errors.New("landscape detail cell is incompatible with its 16-interval source patches")
	}
	v := *s
	v.detailScale = [2]float32{32 * float32(1/float64(verticesX-1)), 32 * float32(1/float64(verticesY-1))}
	return &v, nil
}
func (s *Surface) DetailScale() [2]float32 { return s.detailScale }
