// SPDX-License-Identifier: MIT
package nap

import "math"

type currentCullOccurrence struct {
	namespace *currentCullNamespace
	identity  CurrentImportIdentity
	item      CurrentDrawObject
}
type currentCullDescriptor struct {
	marker                    *currentCullMarker
	namespace                 *currentCullNamespace
	root                      int
	camera                    CurrentCullCamera
	rows                      []currentCullOccurrence
	particles, otherReceivers bool
}

type CurrentCullProjection struct {
	descriptor *currentCullDescriptor
	first, end int
}

func (p *CurrentCullPass) seal() error {
	namespaces := map[*CurrentTree]*currentCullNamespace{p.tree: new(currentCullNamespace)}
	d := &currentCullDescriptor{marker: new(currentCullMarker), namespace: namespaces[p.tree], root: p.root, camera: p.camera}

	if len(p.rows) != 0 {
		d.rows = make([]currentCullOccurrence, len(p.rows))
	}
	for ordinal, borrowed := range p.rows {
		if !borrowed.tree.valid(borrowed.object) || borrowed.tree.nodes[borrowed.object] != borrowed.node {
			return unsupportedCurrent("ordinary cull output lost its actual AV before consumption")
		}
		namespace := namespaces[borrowed.tree]
		if namespace == nil {
			namespace = new(currentCullNamespace)
			namespaces[borrowed.tree] = namespace
		}
		n := borrowed.node

		if err := n.prepareDeferredFiles(); err != nil {
			return err
		}
		item := CurrentDrawObject{View: CurrentView{Import: -1, Root: p.root, Space: -1}, Object: borrowed.object, Particle: n.particle(), LegacyParticle: n.legacyParticle()}
		var identity CurrentImportIdentity
		if origin := n.currentDrawImport(); origin != nil {
			for index, candidate := range borrowed.tree.imports {
				if candidate == origin {
					item.View.Import = index
					identity = origin.Identity()
					if origin.rig != nil {
						item.Source = origin.rig.sourcePath
					}
					break
				}
			}
		}

		d.particles = d.particles || item.Particle || item.LegacyParticle
		d.otherReceivers = d.otherReceivers || namespace != d.namespace || item.View.Import < 0
		d.rows[ordinal] = currentCullOccurrence{namespace: namespace, identity: identity, item: item}
	}
	p.projection = CurrentCullProjection{descriptor: d, end: len(d.rows)}
	p.complete = true
	return nil
}

func (p *CurrentCullPass) Projection() (CurrentCullProjection, error) {
	if p == nil || p.currentCullState == nil || !p.active || !p.complete || p.tree == nil || p.tree.ordinaryCull != p.currentCullState {
		return CurrentCullProjection{}, unsupportedCurrent("ordinary cull output is absent, incomplete or closed")
	}
	return p.projection, nil
}

func (p CurrentCullProjection) IsZero() bool { return p.descriptor == nil }

func (p CurrentCullProjection) ImportedParticleRole() bool {
	d := p.descriptor
	return d != nil && p.first == 0 && p.end == len(d.rows) && d.particles && !d.otherReceivers
}

func (p CurrentCullProjection) CheckUnitShaderSpan(s *CurrentTree, root int) error {
	if err := p.validateTree(s); err != nil {
		return err
	}
	call, proof := s.ordinaryCull, s.plotCloneRequest
	if call == nil || !call.roleStarted || call.published || !call.projection.ImportedParticleRole() ||
		proof == nil || !proof.enabled || proof.capture == nil || !proof.capture.active ||
		proof.capture.root != root || root != p.descriptor.root {
		return unsupportedCurrent("Unit span has no active particle role capture")
	}
	return nil
}

func (p CurrentCullProjection) Len() int {
	if p.descriptor == nil {
		return 0
	}
	return p.end - p.first
}
func (p CurrentCullProjection) check() error {
	if p.descriptor == nil || p.descriptor.marker == nil || p.first < 0 || p.end < p.first || p.end > len(p.descriptor.rows) {
		return unsupportedCurrent("cull projection lacks its completed output span")
	}
	return nil
}

func (p CurrentCullProjection) Slice(first, end int) (CurrentCullProjection, error) {
	if err := p.check(); err != nil {
		return CurrentCullProjection{}, err
	}
	if first < 0 || end < first || end > p.Len() {
		return CurrentCullProjection{}, unsupportedCurrent("cull span is outside its original output")
	}
	return CurrentCullProjection{descriptor: p.descriptor, first: p.first + first, end: p.first + end}, nil
}

func (p CurrentCullProjection) Segments() ([]CurrentCullProjection, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	var spans []CurrentCullProjection
	for first := p.first; first < p.end; {
		row := p.descriptor.rows[first]
		end := first + 1
		for end < p.end && row.item.View.Import >= 0 {
			next := p.descriptor.rows[end]
			if row.namespace != next.namespace || row.identity != next.identity || row.item.View != next.item.View || row.item.Source != next.item.Source {
				break
			}
			end++
		}
		spans = append(spans, CurrentCullProjection{descriptor: p.descriptor, first: first, end: end})
		first = end
	}
	return spans, nil
}

func (p CurrentCullProjection) Row(index int) (CurrentDrawObject, error) {
	if err := p.check(); err != nil {
		return CurrentDrawObject{}, err
	}
	if index < 0 || index >= p.Len() {
		return CurrentDrawObject{}, unsupportedCurrent("cull row is outside its reached span")
	}
	row := p.descriptor.rows[p.first+index]
	if row.namespace != p.descriptor.namespace {
		return CurrentDrawObject{}, unsupportedCurrent("cull publication has no qualified mapping for its foreign AV namespace")
	}
	item := row.item
	item.cull = CurrentCullProjection{descriptor: p.descriptor, first: p.first + index, end: p.first + index + 1}
	return item, nil
}

func (p CurrentCullProjection) ImportIdentity() (CurrentImportIdentity, error) {
	if err := p.check(); err != nil {
		return CurrentImportIdentity{}, err
	}
	if p.Len() == 0 {
		return CurrentImportIdentity{}, unsupportedCurrent("empty cull output has no import")
	}
	first := p.descriptor.rows[p.first]
	for index := p.first; index < p.end; index++ {
		row := p.descriptor.rows[index]
		if row.namespace != p.descriptor.namespace || row.identity != first.identity || row.item.View != first.item.View || row.item.Source != first.item.Source {
			return CurrentImportIdentity{}, unsupportedCurrent("cull span has more than one physical import")
		}
	}
	return first.identity, nil
}

func (p CurrentCullProjection) CheckCamera(camera CurrentCullCamera) error {
	if err := p.check(); err != nil {
		return err
	}
	a, b := p.descriptor.camera, camera
	if a.known != b.known || a.lodKnown != b.lodKnown || a.forceKnown != b.forceKnown ||
		a.forceLevel != b.forceLevel || math.Float32bits(a.lodAdjust) != math.Float32bits(b.lodAdjust) ||
		a.view.PerspectiveKnown != b.view.PerspectiveKnown || a.view.Perspective != b.view.Perspective {
		return unsupportedCurrent("cull projection changed its ordinary camera/profile")
	}
	for index, value := range a.view.Eye {
		if math.Float32bits(value) != math.Float32bits(b.view.Eye[index]) {
			return unsupportedCurrent("cull projection changed its camera eye words")
		}
	}
	for index, value := range a.view.Basis {
		if math.Float32bits(value) != math.Float32bits(b.view.Basis[index]) {
			return unsupportedCurrent("cull projection changed its camera basis words")
		}
	}
	for index, value := range a.view.Frustum {
		if math.Float32bits(value) != math.Float32bits(b.view.Frustum[index]) {
			return unsupportedCurrent("cull projection changed its camera frustum words")
		}
	}
	return nil
}

func (p CurrentCullProjection) checkEyeBasis(eye *NIFVec3, basis *NIFMatrix3Raw) error {
	if err := p.check(); err != nil {
		return err
	}
	if !p.descriptor.camera.known || eye == nil || basis == nil {
		return unsupportedCurrent("executed draw requires its actual assigned camera")
	}
	for index, value := range [3]float32{eye.X, eye.Y, eye.Z} {
		if math.Float32bits(value) != math.Float32bits(p.descriptor.camera.view.Eye[index]) {
			return unsupportedCurrent("executed draw changed its assigned camera eye")
		}
	}
	for index, value := range basis {
		if math.Float32bits(value) != math.Float32bits(p.descriptor.camera.view.Basis[index]) {
			return unsupportedCurrent("executed draw changed its assigned camera basis")
		}
	}
	return nil
}

func (p CurrentCullProjection) validateTree(s *CurrentTree) error {
	if err := p.check(); err != nil {
		return err
	}
	if s == nil || !s.valid(p.descriptor.root) {
		return unsupportedCurrent("executed draw lost its physical root")
	}
	if s.cullPublication == p.descriptor.marker && s.cullPublicationSelf == s {
		return nil
	}
	call := s.ordinaryCull
	if call == nil || !call.active || !call.complete || call.tree != s || call.projection.descriptor != p.descriptor {
		return unsupportedCurrent("executed draw has no matching active call or completed direct snapshot")
	}
	return nil
}

func (p CurrentCullProjection) validateItem(s *CurrentTree, item CurrentDrawObject) error {
	if err := p.validateTree(s); err != nil {
		return err
	}
	if p.Len() != 1 || item.cull != p {
		return unsupportedCurrent("executed draw needs one exact output ordinal")
	}
	want, err := p.Row(0)
	if err != nil {
		return err
	}
	if item != want || !s.valid(item.Object) {
		return unsupportedCurrent("executed draw changed its output occurrence")
	}
	row, node := p.descriptor.rows[p.first], s.nodes[item.Object]
	if item.View.Import < 0 {
		if node.currentDrawImport() != nil {
			return unsupportedCurrent("generated cull occurrence acquired a foreign import")
		}
	} else if item.View.Import >= len(s.imports) || node.currentDrawImport() != s.imports[item.View.Import] || s.imports[item.View.Import].Identity() != row.identity {
		return unsupportedCurrent("executed draw lost its original import identity")
	}
	if call := s.ordinaryCull; call != nil && call.projection.descriptor == p.descriptor {
		borrowed := call.rows[p.first]
		if borrowed.tree != s || borrowed.node != node || borrowed.object != item.Object {
			return unsupportedCurrent("executed draw lost its actual borrowed AV")
		}
	}
	return nil
}

func (p CurrentCullProjection) validateView(s *CurrentTree, view CurrentView) error {
	if err := p.validateTree(s); err != nil {
		return err
	}
	if view.Space != -1 || view.Root != p.descriptor.root {
		return unsupportedCurrent("executed Unit draw requires its exact world-space root")
	}
	for index := 0; index < p.Len(); index++ {
		item, err := p.Row(index)
		if err != nil {
			return err
		}
		if item.View != view {
			return unsupportedCurrent("executed draw span changed its import/view")
		}
		if err := item.cull.validateItem(s, item); err != nil {
			return err
		}
	}
	return nil
}

func (p CurrentCullProjection) CheckRow(index int, item CurrentDrawObject) error {
	want, err := p.Row(index)
	if err != nil {
		return err
	}
	if item != want {
		return unsupportedCurrent("packet changed its executed output ordinal")
	}
	return nil
}

func (s *CurrentTree) CheckCullDrawOccurrence(item CurrentDrawObject) error {
	return item.cull.validateItem(s, item)
}

func (s *CurrentTree) beginCullShaderRole(root int) error {
	if p := s.ordinaryCull; p != nil {
		if !p.active || !p.complete || p.root != root || p.roleStarted || p.published || p.snapshotClone != nil {
			return unsupportedCurrent("ordinary cull shader role is closed or already consumed")
		}
		p.roleStarted = true
	}
	return nil
}

func (s *CurrentTree) bindCullPublication(root int, snapshot *CurrentTree) error {
	p := s.ordinaryCull
	if p == nil {
		return nil
	}
	if !p.active || !p.complete || !p.roleStarted || p.published || p.snapshotClone != nil || p.root != root || snapshot == nil || snapshot.cullPublication != nil {
		return unsupportedCurrent("ordinary cull snapshot lacks its one completed publication call")
	}
	if err := s.validateCullSnapshotRows(p.projection, snapshot); err != nil {
		return err
	}

	snapshot.cullPublication = p.projection.descriptor.marker
	snapshot.cullPublicationSelf = snapshot
	p.published = true
	return nil
}

func (s *CurrentTree) CompleteCullPacket(projection CurrentCullProjection) error {
	if s != nil && s.ordinaryCull != nil && s.ordinaryCull.ordinaryShaderClaim {
		return unsupportedCurrent("ordinary packet is reserved by its interleaved shader publication until Cull closes")
	}
	return s.completeCullPublication(projection, nil)
}
