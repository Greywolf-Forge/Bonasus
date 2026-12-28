package nap

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"

	"bonasusx5/internal/assets"
)

type KFMSequence struct {
	ID, Root    uint32
	Name, File  string
	Transitions []KFMTransition
}
type KFMTransition struct {
	Target, Kind uint32
	ValueBits    uint32
	TextPairs    [][2]string
	Records      [][2]uint32

	TextSource *KFMTextTransition
}
type KFMManager struct {
	AssetRef

	RequestedFile string

	currentSourceDirectory *string

	Version          string
	FooterEnd        int
	Model, Master    string
	DefaultKinds     [2]uint32
	DefaultDurations [2]float32
	Sequences        []KFMSequence
	TextDefaultPaths *KFMTextDefaultPaths

	ByteOrder *uint8
}

type kfmReader struct {
	nifPayload
	err       error
	bigEndian bool
}

func (r *kfmReader) word() uint32 {
	if r.err != nil {
		return 0
	}
	v, err := r.take(4)
	if err != nil {
		r.err = err
		return 0
	}
	if r.bigEndian {
		return binary.BigEndian.Uint32(v)
	}
	return binary.LittleEndian.Uint32(v)
}
func (r *kfmReader) str() string {
	if r.err != nil {
		return ""
	}
	size := r.word()
	if r.err != nil {
		return ""
	}
	if uint64(size) > uint64(r.remaining()) {
		r.err = io.ErrUnexpectedEOF
		return ""
	}
	v, err := r.take(int(size))
	r.err = err
	return string(v)
}
func (r *kfmReader) count(minBytes int) int {
	n := r.word()
	if uint64(n) > uint64(r.remaining()/minBytes) {
		r.err = io.ErrUnexpectedEOF
		return 0
	}
	return int(n)
}

func trimAssetSuffix(name, suffix string) string {
	i := len(name) - len(suffix)
	if i >= 0 && strings.EqualFold(name[i:], suffix) {
		return name[:i]
	}
	return name
}

func DecodeKFM(data []byte) (*KFMManager, error) {
	envelope, err := readKFMEnvelope(data)
	if err != nil {
		return nil, err
	}
	if envelope.version == "1.0" {
		return decodeKFMText(envelope.reader.data, len(data))
	}
	return decodeKFMBinary(data, envelope, nil)
}

func decodeKFMBinary(data []byte, envelope kfmEnvelope, physical *currentKFMBinaryFrame) (*KFMManager, error) {
	r := envelope.reader
	legacy := envelope.version == "1.2.4b"
	m := &KFMManager{Version: envelope.version, ByteOrder: envelope.byteOrder}
	if physical != nil {
		physical.reader = &r
		physical.metadata = m
	}
	var err error
	var model, master *currentKFMString
	if physical != nil {
		model = &physical.tool.model
		master = &physical.tool.master
	}
	m.Model, err = kfmBinaryString(&r, physical, model, "KFM input: model")
	if err != nil {
		return nil, physical.stopped(err)
	}
	m.Master, err = kfmBinaryString(&r, physical, master, "KFM input: master")
	if err != nil {
		return nil, physical.stopped(err)
	}
	for i := range m.DefaultKinds {
		m.DefaultKinds[i] = kfmBinaryWord(&r, physical, "KFM input: default kind")
		if r.err != nil {
			return nil, physical.stopped(r.err)
		}
		if physical != nil {
			physical.tool.defaults[i].kind = m.DefaultKinds[i]
		}
	}
	for i := range m.DefaultDurations {
		bits := kfmBinaryWord(&r, physical, "KFM input: default duration")
		if r.err != nil {
			return nil, physical.stopped(r.err)
		}
		m.DefaultDurations[i] = math.Float32frombits(bits)
		if physical != nil {
			physical.tool.defaults[i].durationBits = bits
		}
	}
	minimum := 16
	if legacy {
		minimum = 20
	}
	count := kfmBinaryCount(&r, physical, "KFM input: action count", minimum)
	if r.err != nil {
		return nil, physical.stopped(r.err)
	}
	if physical != nil {
		physical.actionCount = count
	} else {
		m.Sequences = make([]KFMSequence, 0, int(count))
	}
	for i := uint32(0); i < count; i++ {
		if physical != nil {
			physical.beginAction(int(i))
		}
		m.Sequences = append(m.Sequences, KFMSequence{})
		s := &m.Sequences[len(m.Sequences)-1]
		s.ID = kfmBinaryWord(&r, physical, "KFM input: action ID")
		if r.err != nil {
			return nil, physical.stopped(r.err)
		}
		if physical != nil {
			physical.action.id = uint16(s.ID)
		}
		if legacy {
			s.Name, err = kfmBinaryDiscardedName(&r, physical)
			if err != nil {
				return nil, physical.stopped(err)
			}
		}
		var file *currentKFMString
		if physical != nil {
			file = &physical.action.file
		}
		s.File, err = kfmBinaryString(&r, physical, file, "KFM input: action KF token")
		if err != nil {
			return nil, physical.stopped(err)
		}
		if !legacy {
			name := trimAssetSuffix(s.File, ".kf")
			model := trimAssetSuffix(m.Model, ".nif")
			s.Name = strings.TrimPrefix(strings.TrimPrefix(name, model+"_"), m.Master+"_")
		}
		s.Root = kfmBinaryWord(&r, physical, "KFM input: action root")
		if r.err != nil {
			return nil, physical.stopped(r.err)
		}
		if physical != nil {
			physical.action.root = uint16(s.Root)
		}
		transitions := kfmBinaryCount(&r, physical, "KFM input: transition count", 8)
		if r.err != nil {
			return nil, physical.stopped(r.err)
		}
		if physical != nil {
			physical.transitionCount = transitions
		} else {
			s.Transitions = make([]KFMTransition, 0, int(transitions))
		}
		for j := uint32(0); j < transitions; j++ {
			s.Transitions = append(s.Transitions, KFMTransition{})
			t := &s.Transitions[len(s.Transitions)-1]
			t.Target = kfmBinaryWord(&r, physical, "KFM input: transition target")
			if r.err != nil {
				return nil, physical.stopped(r.err)
			}
			if physical != nil {
				physical.target = t.Target
			}
			t.Kind = kfmBinaryWord(&r, physical, "KFM input: transition kind")
			if r.err != nil {
				return nil, physical.stopped(r.err)
			}
			if physical != nil {
				physical.beginTransition(t.Target, t.Kind)
			}
			if t.Kind > 5 {
				if physical != nil {
					return nil, physical.stopped(unsupportedCurrent("KFM physical transition kind %d is not qualified", t.Kind))
				}
				return nil, fmt.Errorf("invalid KFM transition kind %d", t.Kind)
			}

			if t.Kind == 5 || (t.Kind == 4 && (!legacy || physical != nil)) {
				if physical != nil {
					if err := physical.finishTransition(); err != nil {
						return nil, physical.stopped(err)
					}
				}
				continue
			}
			if legacy && physical == nil && t.Kind != 0 && t.Kind != 2 {
				return nil, fmt.Errorf("unsupported legacy KFM transition kind %d", t.Kind)
			}
			t.ValueBits = kfmBinaryWord(&r, physical, "KFM input: transition duration")
			if r.err != nil {
				return nil, physical.stopped(r.err)
			}
			if physical != nil {
				physical.transition.durationBits = t.ValueBits
			}
			pairs := kfmBinaryCount(&r, physical, "KFM input: text pair count", 8)
			if r.err != nil {
				return nil, physical.stopped(r.err)
			}
			if physical != nil {
				physical.pairCount = pairs
			} else {
				t.TextPairs = make([][2]string, 0, int(pairs))
			}
			for k := uint32(0); k < pairs; k++ {
				var first, second *currentKFMString
				if physical != nil {
					physical.beginPair()
					first = &physical.pair.first
					second = &physical.pair.second
				}
				a, err := kfmBinaryString(&r, physical, first, "KFM input: first text key")
				if err != nil {
					return nil, physical.stopped(err)
				}
				b, err := kfmBinaryString(&r, physical, second, "KFM input: second text key")
				if err != nil {
					return nil, physical.stopped(err)
				}
				if physical != nil {
					if err := physical.appendPair(); err != nil {
						return nil, physical.stopped(err)
					}
				}
				t.TextPairs = append(t.TextPairs, [2]string{a, b})
			}
			records := kfmBinaryCount(&r, physical, "KFM input: transition record count", 8)
			if r.err != nil {
				return nil, physical.stopped(r.err)
			}

			if legacy && physical == nil && records != 0 {
				return nil, errors.New("unsupported nonempty legacy KFM transition record list")
			}
			if physical != nil {
				physical.chainCount = records
			} else {
				t.Records = make([][2]uint32, 0, int(records))
			}
			for k := uint32(0); k < records; k++ {
				id := kfmBinaryWord(&r, physical, "KFM input: transition sequence")
				if r.err != nil {
					return nil, physical.stopped(r.err)
				}
				if physical != nil {
					physical.chain.sequence = uint16(id)
					physical.chainSequenceKnown = true
					physical.chainValueKnown = false
				}
				value := kfmBinaryWord(&r, physical, "KFM input: transition value")
				if r.err != nil {
					return nil, physical.stopped(r.err)
				}
				if physical != nil {
					physical.chain.valueBits = value
					physical.chainValueKnown = true
					if err := physical.appendChain(); err != nil {
						return nil, physical.stopped(err)
					}
				}
				t.Records = append(t.Records, [2]uint32{id, value})
			}
			if physical != nil {
				if err := physical.finishTransition(); err != nil {
					return nil, physical.stopped(err)
				}
			}
		}
		if r.err != nil {
			return nil, physical.stopped(r.err)
		}
		if physical != nil {
			if err := physical.finishAction(); err != nil {
				return nil, physical.stopped(err)
			}
		} else if s.Name == "" || s.File == "" {
			return nil, errors.New("KFM sequence lacks its name or resource")
		}
	}
	tail := kfmBinaryWord(&r, physical, "KFM input: group count")
	if r.err != nil {
		return nil, physical.stopped(r.err)
	}
	if physical != nil {
		physical.groupCount = tail
	}
	if tail != 0 {
		if physical != nil {
			physical.phase = "KFM input: allocate group"
			return nil, physical.stopped(unsupportedCurrent("KFM populated group receiver is not qualified"))
		}
		return nil, fmt.Errorf("unsupported KFM post-sequence records %d", tail)
	}
	if physical == nil && r.remaining() != 0 {
		return nil, fmt.Errorf("unexpected %d trailing KFM bytes", r.remaining())
	}
	m.FooterEnd = len(data) - r.remaining()
	if physical != nil {
		physical.phase = "KFM input: complete"
	}
	return m, nil
}

func LoadKFM(c *assets.Catalog, name string) (*KFMManager, error) {
	return ProcessEffects().LoadKFM(c, name)
}

var ErrAbsentAction = errors.New("absent KFM sequence")

func (m *KFMManager) Action(id uint16) (KFMSequence, error) {
	var matched *KFMSequence
	for i := range m.Sequences {
		a := &m.Sequences[i]
		if uint16(a.ID) != id {
			continue
		}
		if matched != nil {
			return KFMSequence{}, fmt.Errorf("ambiguous KFM sequence %d", id)
		}
		matched = a
	}
	if matched == nil {
		return KFMSequence{}, fmt.Errorf("%w %d", ErrAbsentAction, id)
	}
	return *matched, nil
}
