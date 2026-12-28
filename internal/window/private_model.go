//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
)

type privatePoseCamera struct {
	eye   nap.NIFVec3
	basis nap.NIFMatrix3Raw
}

type privatePartBinding struct {
	pose              *nap.Pose
	shape, part, slot int
	dark              bool
	darkUV            spatialUV
	layerUV           []sceneLayerUV
	material          [3]nap.NIFVec3
}

type privateModel struct {
	launch                         *launchPad
	view                           actorView
	viewport                       nodeRef
	source                         gfc.ModelGraphic
	art                            string
	params                         [3]float32
	background                     bool
	actorZ                         float32
	layoutDirty                    bool
	environmentCamera, actorCamera *privatePoseCamera
	actorTransform                 *nap.NIFTransformRaw
	poses                          []nap.PrivateMotion
	clock                          nap.InlineTimeCache
	animated                       bool
	bindings                       []privatePartBinding
	draws                          []privatePoseDraw
	lights                         []nap.StaticLightRig
	lateReport                     SceneReport
	pendingPrefix                  string
	key                            movieKey
	root, actor, camera            nodeRef
	displayTarget                  spatialTargetBorrow
	rect                           gfc.Rect
	figures                        spatialFigure
	report                         ModelReport
	stamp                          time.Time
	rate, angle, yaw, delay, speed float32
	descending                     bool
	cameraMode                     int32
	elevation, targetZ             float32
	autoCamera                     bool
}

func (s *scene) privateModel(parent nodeRef, scr gfc.Screen, v gfc.ScreenWidget, report *SceneReport) (nodeRef, error) {
	root := s.add(parent, "Control")
	s.set(root, "set_mouse_filter", 2)
	if v.Model == nil {
		return root, errors.New("model graphic lacks source")
	}
	key := movieKey{scr.Handle(), scr.Activation(), v.Allocation()}
	if old := s.previous; old != nil && s.tree.frame.SameOwner(old.frame) && v.Rect.Width > 0 && v.Rect.Height > 0 {
		for _, prev := range old.models {
			if prev.key != key || prev.view.container == nil || prev.art != v.Art || prev.params != v.ModelParams || prev.background != v.ModelBackground || !samePrivateSource(prev.source, *v.Model) {
				continue
			}
			if v.Model.Ship != nil && (prev.rect.Width != v.Rect.Width || prev.rect.Height != v.Rect.Height) {
				continue
			}

			m := *prev
			m.root, m.rect, m.rate, m.source = root, v.Rect, v.Model.Rate, *v.Model
			m.layoutDirty = prev.rect.Width != v.Rect.Width || prev.rect.Height != v.Rect.Height
			m.figures = spatialFigure{}
			s.tree.models = append(s.tree.models, &m)
			s.transferActor(prev.view, prev.root, root, &prev.figures, &m.figures, report)
			return root, s.err
		}
	}
	m := &privateModel{root: root, key: key, source: *v.Model, art: v.Art, params: v.ModelParams, background: v.ModelBackground,
		rect: v.Rect, stamp: time.Now(), rate: v.Model.Rate, yaw: -30, delay: 6, descending: true, cameraMode: 1, elevation: 30, targetZ: 28, autoCamera: true,
		environmentCamera: new(privatePoseCamera), actorCamera: new(privatePoseCamera),
		pendingPrefix: scr.Name + "/" + v.Name,
		report:        ModelReport{Widget: v.Name, NIF: v.Art, Environment: v.Model.Environment}}
	textureStart, pendingStart := len(report.Textures), len(report.PendingGraphics)
	defer func() { m.view.remember(report, textureStart, pendingStart) }()
	building, info := v.Model.Building, v.Model.Info
	actorZ := float32(28)
	scale := float32(math.Abs(float64(v.ModelParams[2])))
	if building != nil {
		m.cameraMode, m.yaw, m.elevation, m.targetZ = 3, 20, 7, 23
		m.autoCamera = building.Domain != 0 && !building.NoRotate
		actorZ = .1
		if building.Domain == 4 {
			m.yaw = 200
			m.angle = math.Float32frombits(0x4016cbe4)
		}
		scale = float32(math.Abs(float64(building.InterfaceScale) * float64(building.Scale) * float64(v.ModelParams[2])))
	}
	if info != nil {
		if info.Show != gfc.WidgetShowLand && info.Show != gfc.WidgetShowWater {
			return root, errors.New("private Info model has no SDK presentation")
		}
		m.cameraMode, m.yaw, m.elevation, m.targetZ = 3, 20, 7, 23
		m.autoCamera = v.ModelBackground
		actorZ = .1
		scale = float32(math.Abs(float64(info.InterfaceScale) * float64(info.Scale) * float64(v.ModelParams[2])))
	}
	m.actorZ = actorZ
	s.tree.models = append(s.tree.models, m)

	if v.Hidden || v.Rect.Width == 0 || v.Rect.Height == 0 {
		return root, s.err
	}
	if s.w.textures.catalog == nil {
		return root, errors.New("private model has no active catalog")
	}
	vp, port := s.privateTargetNodes(root, v.Rect)
	m.viewport, m.view.container = vp, port
	if s.err != nil {
		return root, s.err
	}
	var targetErr error
	m.displayTarget, targetErr = s.w.borrowSpatialTarget(vp)
	if targetErr != nil {
		return root, targetErr
	}
	if v.Model.Ship != nil {
		return root, s.spaceShipModel(m, vp, v.Model.Ship, report)
	}
	m.camera = s.add(vp, "Camera3D")
	m.updateCamera(s, true)
	issue := func(msg string) {
		report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s/%s: %s", scr.Name, v.Name, msg))
	}
	draw := func(node nodeRef, src loadedGround, pose *nap.Pose, override string, background bool) error {
		m.report.Sources = append(m.report.Sources, src.nif.Source.Layer+"/"+src.nif.Source.Path+" "+src.nif.SHA256)
		m.draws = append(m.draws, privatePoseDraw{node: node, source: src, pose: pose, override: override, background: background, attempted: make([]bool, len(pose.Shapes))})
		return m.bindVisiblePose(s, &m.draws[len(m.draws)-1], report)
	}
	pool, err := s.w.SharedGeometryResidency()
	if err != nil {
		return root, err
	}
	skinCPU, err := pool.SkinCPUProjection()
	if err != nil {
		return root, err
	}
	var environment loadedGround
	var environmentPose *nap.Pose
	if v.Model.Environment != "" {
		var err error
		environment, err = s.w.groundSource("", v.Model.Environment)
		if err != nil {
			return root, err
		}
		environmentPose, err = environment.rig.PrivateEnvironment()
		if err != nil {
			return root, fmt.Errorf("%s: %w", environment.path, err)
		}
		m.bindPoseCamera(environmentPose, true)
		if err := environmentPose.EnableSoftwareSkin(skinCPU, 1); err != nil {
			return root, err
		}
		if err = m.startPose(environmentPose, nil); err != nil {
			return root, fmt.Errorf("%s: %w", environment.path, err)
		}
		if m.lights, err = environmentPose.PrivateLights(); err != nil {
			return root, err
		}
	} else if building != nil || info != nil {
		m.lights = []nap.StaticLightRig{widgetDirectionalLight()}
	}
	drawEnvironment := func() error {
		if environmentPose == nil {
			return nil
		}
		return draw(vp, environment, environmentPose, "", true)
	}

	water := info != nil && info.Show == gfc.WidgetShowWater && v.ModelBackground
	if !water {
		if err := drawEnvironment(); err != nil {
			return root, err
		}
	}

	m.actor = s.add(vp, "Node3D")
	m.actorTransform = &nap.NIFTransformRaw{Scale: 1, Translation: nap.NIFVec3{Z: actorZ}}
	m.updateActorTransform()
	if scale == 0 {
		if water {
			return root, errors.Join(s.err, drawEnvironment())
		}
		return root, s.err
	}
	kfm := ""
	var action uint16
	if building != nil {
		kfm, action = building.KFM, 1
	} else if info != nil {
		kfm = info.KFM
		switch info.Kind {
		case gfc.InfoGraphicBonus:
			action = 1
		case gfc.InfoGraphicImprovement:
			action = 3
		default:
			return root, errors.New("unknown private Info catalog")
		}
	}
	if strings.EqualFold(kfm, "None") {
		kfm = ""
	}
	main, e := s.w.groundSource(kfm, v.Art)
	if e != nil {
		return root, e
	}
	m.figures.resource = main
	base := main.rig.Instance()
	if kfm != "" {
		clip := s.w.groundClip(kfm, main, action)
		if clip.clip != nil {
			m.view.clip = clip.clip
			m.figures.clip, e = clip.clip.OnPose(base)
			if e != nil {
				return root, e
			}
			if clip.kf != nil {
				m.report.Sources = append(m.report.Sources, clip.kf.Source.Layer+"/"+clip.kf.Source.Path+" "+clip.kf.SHA256)
			}
		} else if !clip.absent {
			return root, errors.Join(fmt.Errorf("private model %s action %d could not be loaded", kfm, action), clip.err)
		}

		m.report.Sources = append(m.report.Sources, main.kfm.Source.Layer+"/"+main.kfm.Source.Path+" "+main.kfm.SHA256)
	}
	m.figures.mesh = base
	if e = base.PlacePrivateModel(environmentPose, scale, m.actorTransform); e != nil {
		return root, e
	}
	m.bindPoseCamera(base, false)
	if err := base.EnableSoftwareSkin(skinCPU, 1); err != nil {
		return root, err
	}
	if e = m.startPose(base, m.figures.clip); e != nil {
		return root, fmt.Errorf("%s: %w", main.path, e)
	}
	if e = draw(m.actor, main, base, v.Model.Texture, false); e != nil {
		return root, e
	}
	for _, name := range v.Model.Attachments {
		src, e := s.w.groundSource("", name)
		if e != nil {
			return root, e
		}
		ext := src.rig.Instance()
		m.bindPoseCamera(ext, false)
		if err := ext.EnableSoftwareSkin(skinCPU, 1); err != nil {
			return root, err
		}
		if e = ext.PlaceModel(base, 1); e == nil {
			e = m.startPose(ext, nil)
		}
		if e != nil {
			issue(name + ": " + e.Error())
			continue
		}
		if e = draw(m.actor, src, ext, "", false); e != nil {
			return root, e
		}
	}
	if water {
		if e = drawEnvironment(); e != nil {
			return root, e
		}
	}
	return root, s.err
}

func privateShader(sh *nap.RestShape, lights []nap.StaticLightRig, primary [4]float32) (string, int, error) {
	if sh.SkinIssue != "" {
		return "", 0, errors.New(sh.SkinIssue)
	}

	mode := sh.Raster.Vertex
	emissiveOnly := mode != nil && mode.Light == 0 && mode.Vertex == 0 && sh.Texturing != nil
	if sh.Material == nil || (len(sh.Normals) != len(sh.Positions) && !(emissiveOnly && len(sh.Normals) == 0)) {
		return "", 0, errors.New("unbound private material or normal stream")
	}
	if sh.Shader != "" {
		return "", 0, fmt.Errorf("unbound private effect %q", sh.Shader)
	}
	if sh.Texturing == nil {
		return privateUntexturedShader(sh, lights)
	}
	view, e := sceneBaseView(sh)
	if e != nil {
		return "", 0, e
	}
	code, slot, e := unitShader(view, [3]float32(primary[:3]))
	if e != nil {
		return "", 0, e
	}

	prefix := "uniform vec3 private_emissive=" + lightRGB(sh.Material.Emissive) + ";uniform vec3 private_ambient=" + lightRGB(sh.Material.Ambient) + ";uniform vec3 private_diffuse=" + lightRGB(sh.Material.Diffuse) + ";varying vec3 scene_light;void vertex(){vec3 lit=private_emissive;"
	if !emissiveOnly {
		prefix += "vec3 pos=(MODEL_MATRIX*vec4(VERTEX,1.)).xyz;vec3 n=normalize(mat3(MODEL_MATRIX)*vec3(CUSTOM0.x,CUSTOM0.z,-CUSTOM0.y));"
		terms, err := privateLightTerms(lights, "private_ambient", "private_diffuse")
		if err != nil {
			return "", 0, err
		}
		prefix += terms
	}
	prefix += "scene_light=clamp(lit,vec3(0.),vec3(1.));}"

	code = strings.Replace(code, "void fragment()", prefix+"void fragment()", 1)
	start := strings.Index(code, "ALBEDO=")
	end := strings.IndexByte(code[start:], ';') + start
	color := code[start:end]
	multiply := strings.LastIndex(color, "*vec3(")
	if multiply < 0 {
		return "", 0, errors.New("unbound private material diffuse stage")
	}
	code = code[:start] + color[:multiply] + "*scene_light" + code[end:]
	code, e = sceneMaterialLayers(code, sh, "opacity")
	return strings.ReplaceAll(code, "source_color,", ""), slot, e
}

func (m *privateModel) updateCamera(s *scene, first bool) nap.NIFVec3 {
	eye, target, up, fov := privateCamera([3]float32{m.yaw, m.elevation, m.targetZ}, m.cameraMode, m.rect.Width, m.rect.Height)
	s.set(m.camera, "look_at_from_position", movieVector(eye), movieVector(target), movieVector(up))
	if first {
		s.set(m.camera, "set_perspective", fov, 5., 5000.)
		s.set(m.camera, "make_current")
	}
	s.err = errors.Join(s.err, m.updatePoseCamera(eye, target, up))
	return eye
}

func (w *Window) advanceModels(now time.Time) error {
	if w.gui == nil {
		return nil
	}
	s := scene{w: w}
	for _, m := range w.gui.models {
		seconds := now.Sub(m.stamp).Seconds()
		dt := float32(seconds)
		m.stamp = now
		if m.camera == nil {
			continue
		}
		if m.launch != nil {
			pose := w.gui.frame.SpaceShipPose(m.key.screen, m.key.activation)
			if pose != nil && pose != m.launch.pose {
				if err := m.paintLaunch(&s, pose); err != nil {
					return err
				}
			}
			continue
		}
		changed := false
		if m.autoCamera {
			m.delay = max(float32(0), m.delay-dt)
		}
		if m.autoCamera && m.delay == 0 {
			m.yaw = float32(math.Remainder(float64(m.yaw), 360))
			if m.yaw < -35 {
				m.descending = false
			} else if m.yaw > 35 {
				m.descending = true
			}
			delta := dt
			if m.descending {
				delta = -delta
			}
			m.speed = max(float32(-3), min(float32(3), m.speed+delta))
			m.yaw += m.speed * dt
			changed = true
		}
		if m.rate != 0 {
			m.angle += dt * m.rate
			if m.actorTransform == nil {
				s.set(m.actor, "set_rotation", vec3{0, -m.angle, 0})
			}
			changed = true
		}
		if changed && m.source.Ship == nil {
			m.updateCamera(&s, false)
		}
		if s.err != nil {
			return s.err
		}
		if m.animated {
			m.figures.elapsed += seconds
			changed = true
		}
		if changed {
			if err := m.samplePoses(); err != nil {
				return err
			}
			if err := m.publishPoses(&s); err != nil {
				return err
			}
		}
	}
	return s.err
}

func widgetDirectionalLight() nap.StaticLightRig {
	a, b := float64(math.Float32frombits(0xc00074cc)), float64(math.Float32frombits(0x3edf66f3))
	ca, sa := float32(math.Cos(a)), float32(math.Sin(a))
	cb, sb := float32(math.Cos(b)), float32(math.Sin(b))
	return nap.StaticLightRig{Direction: [3]float32{ca, -sa * cb, sa * sb}, Ambient: [3]float32{.3, .3, .3}, Diffuse: [3]float32{1, 1, 1}, Dimmer: 1, Enabled: true}
}
