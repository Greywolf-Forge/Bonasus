package presentation

func NewCityParticleGroup() *CityParticleGroup {
	g := new(CityParticleGroup)
	g.constructList()
	return g
}

func (g *CityParticleGroup) constructList() {
	if g.head != nil || g.listRetired {
		return
	}
	head := new(cityParticleInstance)
	head.next, head.previous = head, head
	g.head = head
}

func (g *CityParticleGroup) first() *cityParticleInstance {
	if g.head == nil || g.head.next == g.head {
		return nil
	}
	return g.head.next
}

func (g *CityParticleGroup) next(entry *cityParticleInstance) *cityParticleInstance {
	if entry.next == g.head {
		return nil
	}
	return entry.next
}

func (g *CityParticleGroup) appendEntry(entry *cityParticleInstance) {
	g.constructList()
	previous := g.head.previous
	entry.next, entry.previous = g.head, previous
	g.publishEntry(entry)
}

func (g *CityParticleGroup) publishEntry(entry *cityParticleInstance) {
	g.count++
	g.head.previous = entry
	entry.previous.next = entry
}

func (g *CityParticleGroup) eraseEntry(entry *cityParticleInstance) {
	entry.previous.next, entry.next.previous = entry.next, entry.previous
	g.count--
	entry.next, entry.previous = nil, nil
}
