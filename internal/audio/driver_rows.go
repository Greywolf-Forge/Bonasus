package audio

import "fmt"

type driverRow struct {
	number, handle    int32
	published, remove bool
}

type driverRows struct {
	all                    [driverHandles]driverRow
	flat, spatial, streams []driverRow
}

func (s driverSlots) rows() *driverRows {
	r := new(driverRows)
	for i := range r.all {
		r.all[i].number = int32(i + 1)
	}
	r.flat = r.all[:s.sample2D]
	next := s.sample2D + s.sample3D
	r.spatial = r.all[s.sample2D:next]
	r.streams = r.all[next : next+s.stream2D]
	return r
}

func (r *driverRows) available(spatial, streamed bool) (*driverRow, error) {
	pool, kind := r.flat, "2D sample"
	if spatial {
		pool, kind = r.spatial, "3D sample"
	} else if streamed {
		pool, kind = r.streams, "2D stream"
	}
	for i := range pool {
		if pool[i].handle == 0 {
			return &pool[i], nil
		}
	}
	return nil, fmt.Errorf("all %d %s handles in use", len(pool), kind)
}

func (r *driverRows) script(id int32) *driverRow {
	if id <= 0 || id > int32(len(r.all)) {
		return nil
	}
	row := &r.all[id-1]
	if !row.published {
		return nil
	}
	return row
}

func (row *driverRow) release() {
	if row != nil {
		*row = driverRow{number: row.number}
	}
}
