package session

type scoreState struct {
	hidden, minimized, oos bool
	lastPoll               uint32
	stamps                 []uint32
}

func (s *scoreState) poll(now uint32) bool {
	if now-s.lastPoll <= 500 {
		return false
	}
	s.lastPoll = now
	for _, stamp := range s.stamps {
		if stamp != 0 {
			return true
		}
	}
	return false
}
func (s *scoreState) phase(player int32, now uint32) bool {
	return ((now-s.stamps[player])/1000)&1 == 0
}
func (s *scoreState) expire(player int32, now uint32) {
	if stamp := s.stamps[player]; stamp != 0 && now-stamp > 60000 {
		s.stamps[player] = 0
	}
}
