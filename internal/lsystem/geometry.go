package lsystem

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

type DefinitionPrecision int

const (
	DefinitionPrecision24 DefinitionPrecision = 24
	DefinitionPrecision53 DefinitionPrecision = 53
)

func DefinitionPrecisionForX87ControlWord(word uint16) (DefinitionPrecision, error) {
	switch word {
	case 0x007f:
		return DefinitionPrecision24, nil
	case 0x027f:
		return DefinitionPrecision53, nil
	default:
		return 0, fmt.Errorf("unadmitted L-System x87 control word 0x%04x", word)
	}
}

func (p DefinitionPrecision) valid() bool {
	return p == DefinitionPrecision24 || p == DefinitionPrecision53
}
func (p DefinitionPrecision) mul(a, b float64) float64 {
	if p == DefinitionPrecision24 {
		if v, ok := narrowPC24Result(a, b, a*b, true); ok {
			return v
		}
		v, _ := new(big.Float).SetPrec(24).Mul(new(big.Float).SetFloat64(a), new(big.Float).SetFloat64(b)).Float64()
		return v
	}
	return float64(a * b)
}
func (p DefinitionPrecision) add(a, b float64) float64 {
	if p == DefinitionPrecision24 {
		if v, ok := narrowPC24Result(a, b, a+b, false); ok {
			return v
		}
		v, _ := new(big.Float).SetPrec(24).Add(new(big.Float).SetFloat64(a), new(big.Float).SetFloat64(b)).Float64()
		return v
	}
	return float64(a + b)
}
func (p DefinitionPrecision) sub(a, b float64) float64 {
	if p == DefinitionPrecision24 {
		if v, ok := narrowPC24Result(a, -b, a-b, false); ok {
			return v
		}
		v, _ := new(big.Float).SetPrec(24).Sub(new(big.Float).SetFloat64(a), new(big.Float).SetFloat64(b)).Float64()
		return v
	}
	return float64(a - b)
}

type DefinitionTransform struct {
	Rotation    [9]float32
	Translation [3]float32
	Scale       float32
}

func CompileDefinitionTransform(children []LSystemSourceElement, precision DefinitionPrecision) (DefinitionTransform, error) {
	if !precision.valid() {
		return DefinitionTransform{}, fmt.Errorf("explicit admitted definition precision required")
	}
	tr := DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}
	for _, c := range children {
		if !admittedNamespace(c.XMLName.Space) || len(c.Children) != 0 {
			return DefinitionTransform{}, fmt.Errorf("unadmitted transform element %v", c.XMLName)
		}
		switch strings.ToLower(c.XMLName.Local) {
		case "scale":
			v, err := definitionNumber(c.Text)
			if err != nil {
				return DefinitionTransform{}, err
			}
			tr.Scale = v
		case "translate":
			parts := strings.Split(c.Text, ",")
			if len(parts) != 2 {
				return DefinitionTransform{}, fmt.Errorf("translation requires two coordinates")
			}

			if strings.TrimRight(parts[0], " \t\r\n\v\f") != parts[0] {
				return DefinitionTransform{}, fmt.Errorf("unadmitted whitespace before translation comma")
			}
			x, err := definitionNumber(parts[0])
			if err != nil {
				return DefinitionTransform{}, err
			}
			y, err := definitionNumber(parts[1])
			if err != nil {
				return DefinitionTransform{}, err
			}
			tr.Translation = [3]float32{x, y, 0}
		case "rotate":
			deg, err := definitionNumber(c.Text)
			if err != nil {
				return DefinitionTransform{}, err
			}

			rad := float32(precision.mul(float64(deg), math.Float64frombits(0x3f91df46a2529d39)))
			sin, cos := math.Sincos(float64(rad))
			s, co := float32(sin), float32(cos)
			tr.Rotation = [9]float32{co, s, 0, -s, co, 0, 0, 0, 1}
		default:
			return DefinitionTransform{}, fmt.Errorf("unadmitted definition transform %q", c.XMLName.Local)
		}
	}
	return tr, nil
}

func definitionNumber(text string) (float32, error) {
	s := strings.Trim(text, " \t\r\n\v\f")
	if s == "" || strings.ContainsAny(s, "xXpP_") {
		return 0, fmt.Errorf("unadmitted definition number %q", text)
	}
	v, err := strconv.ParseFloat(s, 32)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("unadmitted definition number %q", text)
	}
	return float32(v), nil
}

type DefinitionDimensions struct{ Width, Height float32 }
type GeometryNode struct {
	Name       string
	Dimensions DefinitionDimensions
}
type GeometryProduction struct {
	Dimensions DefinitionDimensions
	Transforms []DefinitionTransform
}

type RootGeometry struct {
	Source      XMLDocumentSource
	Root        int
	Precision   DefinitionPrecision
	Nodes       []GeometryNode
	Productions []GeometryProduction
}

func CompileRootGeometry(bound DefinitionBindings, root string, precision DefinitionPrecision) (RootGeometry, error) {
	if !precision.valid() {
		return RootGeometry{}, fmt.Errorf("explicit admitted definition precision required")
	}
	out := RootGeometry{Source: bound.Source, Root: -1, Precision: precision, Nodes: make([]GeometryNode, len(bound.Nodes)), Productions: make([]GeometryProduction, len(bound.Productions))}
	seen := map[string]bool{}
	for i, n := range bound.Nodes {
		if n.Name == "" || seen[n.Name] {
			return RootGeometry{}, fmt.Errorf("ambiguous geometry node %q", n.Name)
		}
		seen[n.Name] = true
		if n.Name == root {
			out.Root = i
		}
		dims := DefinitionDimensions{-1, -1}
		for j, text := range []*string{n.WidthText, n.HeightText} {
			if text == nil {
				continue
			}
			v, err := definitionNumber(*text)
			if err != nil {
				return RootGeometry{}, err
			}
			if v < 0 && v != -1 {
				return RootGeometry{}, fmt.Errorf("unadmitted negative node dimension %g", v)
			}
			if j == 0 {
				dims.Width = v
			} else {
				dims.Height = v
			}
		}
		out.Nodes[i] = GeometryNode{Name: n.Name, Dimensions: dims}
	}
	if out.Root < 0 {
		return RootGeometry{}, fmt.Errorf("missing L-System root %q", root)
	}
	adj := make([][]int, len(out.Nodes))
	for i, p := range bound.Productions {
		if p.From < 0 || p.From >= len(out.Nodes) {
			return RootGeometry{}, fmt.Errorf("invalid production From %d", p.From)
		}
		adj[p.From] = append(adj[p.From], i)
		out.Productions[i].Dimensions = DefinitionDimensions{-1, -1}
		if len(p.UnboundTransforms) != 0 {
			if _, err := CompileDefinitionTransform(p.UnboundTransforms, precision); err != nil {
				return RootGeometry{}, fmt.Errorf("unbound transform in production %d: %w", i, err)
			}
		}
		for _, to := range p.To {
			if to.Node < 0 || to.Node >= len(out.Nodes) {
				return RootGeometry{}, fmt.Errorf("invalid production To %d", to.Node)
			}
			tr, err := CompileDefinitionTransform(to.Source.Children, precision)
			if err != nil {
				return RootGeometry{}, err
			}
			out.Productions[i].Transforms = append(out.Productions[i].Transforms, tr)
		}
	}
	resolving := make([]bool, len(out.Nodes))
	var resolveNode func(int) error
	resolveProduction := func(i int) error {
		p := bound.Productions[i]
		cache := &out.Productions[i]
		if cache.Dimensions.Width != -1 {
			return nil
		}
		if len(p.To) == 0 {
			return fmt.Errorf("unadmitted empty production extent %d", i)
		}
		minX, minY := float32(math.MaxFloat32), float32(math.MaxFloat32)
		maxX, maxY := -minX, -minY
		for j, to := range p.To {
			if err := resolveNode(to.Node); err != nil {
				return err
			}
			d := out.Nodes[to.Node].Dimensions
			tr := cache.Transforms[j]

			x := float32(precision.add(precision.mul(float64(tr.Rotation[1]), float64(d.Height)), precision.mul(float64(tr.Rotation[0]), float64(d.Width))))
			y := float32(precision.add(precision.mul(float64(tr.Rotation[3]), float64(d.Width)), precision.mul(float64(tr.Rotation[4]), float64(d.Height))))

			w, err := quantizedExtent(precision.mul(float64(tr.Scale), float64(x)))
			if err != nil {
				return err
			}
			h, err := quantizedExtent(float64(float32(precision.mul(float64(tr.Scale), float64(y)))))
			if err != nil {
				return err
			}
			halfW, halfH := precision.mul(float64(w), 0.5), precision.mul(float64(h), 0.5)
			hiX := float32(precision.add(float64(tr.Translation[0]), halfW))
			loX := float32(precision.sub(float64(tr.Translation[0]), halfW))
			hiY := float32(precision.add(float64(tr.Translation[1]), halfH))
			loY := float32(precision.sub(float64(tr.Translation[1]), halfH))
			if hiX > maxX {
				maxX = hiX
			}
			if loX < minX {
				minX = loX
			}
			if hiY > maxY {
				maxY = hiY
			}
			if loY < minY {
				minY = loY
			}
		}
		cache.Dimensions = DefinitionDimensions{float32(precision.sub(float64(maxX), float64(minX))), float32(precision.sub(float64(maxY), float64(minY)))}
		return nil
	}
	resolveNode = func(i int) error {
		d := out.Nodes[i].Dimensions
		if d.Width != -1 && d.Height != -1 {
			return nil
		}
		if resolving[i] {
			return fmt.Errorf("unresolved dimension cycle at %q", out.Nodes[i].Name)
		}
		if len(adj[i]) == 0 {
			return fmt.Errorf("node %q has missing dimensions and no productions", out.Nodes[i].Name)
		}
		resolving[i] = true
		defer func() { resolving[i] = false }()
		w, h := float32(-math.MaxFloat32), float32(-math.MaxFloat32)
		for _, pi := range adj[i] {
			if err := resolveProduction(pi); err != nil {
				return err
			}
			pd := out.Productions[pi].Dimensions
			if pd.Width > w {
				w = pd.Width
			}
			if pd.Height > h {
				h = pd.Height
			}
		}
		out.Nodes[i].Dimensions = DefinitionDimensions{w, h}
		return nil
	}
	if err := resolveNode(out.Root); err != nil {
		return RootGeometry{}, err
	}
	return out, nil
}

func quantizedExtent(v float64) (float32, error) {
	a := math.Abs(v)
	if math.IsNaN(a) || math.IsInf(a, 0) || a > math.MaxFloat32 {
		return 0, fmt.Errorf("unadmitted transformed extent %g", v)
	}
	integer, frac := math.Modf(a)
	if frac > 0.5 {
		integer++
	}
	return float32(integer), nil
}
