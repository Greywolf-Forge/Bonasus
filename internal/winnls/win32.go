package winnls

const (
	MBPrecomposed  uint32 = 0x1
	LCMapLowercase uint32 = 0x100
	LCMapUppercase uint32 = 0x200

	Win32InvalidParameter   uint32 = 87
	Win32InsufficientBuffer uint32 = 122
)

type Win32Result struct {
	Value        int32
	LastError    uint32
	LastErrorSet bool
}

type Win32CPInfo struct {
	MaxCharSize uint32
	DefaultChar [2]byte
	LeadByte    [12]byte
}

func win32Failure(code uint32) Win32Result {
	return Win32Result{LastError: code, LastErrorSet: true}
}

func (c *CodePage) win32CodePage() (CPInfo, error) {
	info := c.Info()
	if info.CodePage == 0 {
		return CPInfo{}, ErrUninitialized
	}

	if info.CodePage <= 3 || info.CodePage == 42 || info.CodePage == 65000 || info.CodePage == 65001 {
		return CPInfo{}, ErrUnsupported
	}
	return info, nil
}

func (c *CodePage) GetCPInfo(dst *Win32CPInfo) (Win32Result, error) {
	if dst == nil {
		return win32Failure(Win32InvalidParameter), nil
	}
	info, err := c.win32CodePage()
	if err != nil {
		return Win32Result{}, err
	}
	*dst = Win32CPInfo{
		MaxCharSize: uint32(info.MaximumCharacterSize),
		DefaultChar: [2]byte{byte(info.DefaultChar), byte(info.DefaultChar >> 8)},
		LeadByte:    info.LeadBytes,
	}
	return Win32Result{Value: 1}, nil
}

func win32Bytes(src []byte, count int32) ([]byte, error) {
	if count >= 0 {
		if int64(count) > int64(len(src)) {
			return nil, ErrTruncated
		}
		return src[:int(count)], nil
	}
	for i, ch := range src {
		if ch == 0 {
			if int64(i)+1 > 0x7fffffff {
				return nil, ErrUnsupported
			}
			return src[:i+1], nil
		}
	}
	return nil, ErrIncompleteInput
}

func win32Wide(src []uint16, count int32) ([]uint16, error) {
	if count >= 0 {
		if int64(count) > int64(len(src)) {
			return nil, ErrTruncated
		}
		return src[:int(count)], nil
	}
	for i, ch := range src {
		if ch == 0 {
			if int64(i)+1 > 0x7fffffff {
				return nil, ErrUnsupported
			}
			return src[:i+1], nil
		}
	}
	return nil, ErrIncompleteInput
}

func (c *CodePage) MultiByteToWideChar(flags uint32, src []byte, srcCount int32, dst []uint16, dstCount int32) (Win32Result, error) {
	if src == nil || srcCount == 0 || dstCount < 0 || (dst == nil && dstCount != 0) {
		return win32Failure(Win32InvalidParameter), nil
	}
	if int64(dstCount) > int64(len(dst)) {
		return Win32Result{}, ErrTruncated
	}
	info, err := c.win32CodePage()
	if err != nil {
		return Win32Result{}, err
	}
	if flags != MBPrecomposed {
		return Win32Result{}, ErrUnsupported
	}
	input, err := win32Bytes(src, srcCount)
	if err != nil {
		return Win32Result{}, err
	}
	var written int32
	for len(input) != 0 {
		if dstCount != 0 && written == dstCount {
			return win32Failure(Win32InsufficientBuffer), nil
		}
		var ch uint16
		consumed := 1
		if c.IsLeadByte(input[0]) && (len(input) == 1 || input[1] == 0) {
			ch = info.UnicodeDefaultChar
		} else {
			ch, consumed, err = c.DecodeUnit(input)
			if err != nil {
				return Win32Result{}, err
			}
		}
		if dstCount != 0 {
			dst[int(written)] = ch
		}
		written++
		input = input[consumed:]
	}
	return Win32Result{Value: written}, nil
}

func (c *CodePage) WideCharToMultiByte(flags uint32, src []uint16, srcCount int32, dst []byte, dstCount int32) (Win32Result, error) {
	if src == nil || srcCount == 0 || dstCount < 0 || (dst == nil && dstCount != 0) {
		return win32Failure(Win32InvalidParameter), nil
	}
	if int64(dstCount) > int64(len(dst)) {
		return Win32Result{}, ErrTruncated
	}
	if _, err := c.win32CodePage(); err != nil {
		return Win32Result{}, err
	}
	if flags != 0 {
		return Win32Result{}, ErrUnsupported
	}
	input, err := win32Wide(src, srcCount)
	if err != nil {
		return Win32Result{}, err
	}
	var total int64
	for _, ch := range input {
		unit, count, err := c.EncodeUnit(ch)
		if err != nil {
			return Win32Result{}, err
		}
		if dstCount != 0 && total+int64(count) > int64(dstCount) {
			return win32Failure(Win32InsufficientBuffer), nil
		}
		if dstCount != 0 {
			copy(dst[int(total):int(total)+count], unit[:count])
		}
		total += int64(count)
		if total > 0x7fffffff {
			return Win32Result{}, ErrUnsupported
		}
	}
	return Win32Result{Value: int32(total)}, nil
}

func (s *SortData) GetStringTypeW(kind uint32, src []uint16, count int32, dst []uint16) (Win32Result, error) {
	if src == nil || (kind != CType1 && kind != CType2 && kind != CType3) {
		return win32Failure(Win32InvalidParameter), nil
	}
	if s == nil || !s.ready {
		return Win32Result{}, ErrUninitialized
	}
	if count < -1 {
		return Win32Result{}, ErrUnsupported
	}
	input, err := win32Wide(src, count)
	if err != nil {
		return Win32Result{}, err
	}
	if len(dst) < len(input) {
		return Win32Result{}, ErrTruncated
	}
	for i, ch := range input {
		dst[i], err = s.CType(ch, kind)
		if err != nil {
			return Win32Result{}, err
		}
	}
	return Win32Result{Value: 1}, nil
}

func (s *SortData) LCMapStringW(locale, flags uint32, src []uint16, srcCount int32, dst []uint16, dstCount int32) (Win32Result, error) {
	if src == nil || srcCount == 0 || dstCount < 0 {
		return win32Failure(Win32InvalidParameter), nil
	}
	if s == nil || !s.ready {
		return Win32Result{}, ErrUninitialized
	}
	if locale != 0 || (flags != LCMapLowercase && flags != LCMapUppercase) {
		return Win32Result{}, ErrUnsupported
	}
	if int64(dstCount) > int64(len(dst)) {
		return Win32Result{}, ErrTruncated
	}
	input, err := win32Wide(src, srcCount)
	if err != nil {
		return Win32Result{}, err
	}
	for i := 1; i < len(input); i++ {
		if input[i-1] >= 0xd800 && input[i-1] <= 0xdbff && input[i] >= 0xdc00 && input[i] <= 0xdfff {
			return Win32Result{}, ErrUnsupported
		}
	}
	if dstCount == 0 {
		return Win32Result{Value: int32(len(input))}, nil
	}
	for i, ch := range input {
		if i == int(dstCount) {
			return win32Failure(Win32InsufficientBuffer), nil
		}
		if flags == LCMapLowercase {
			dst[i], err = s.Lower(ch)
		} else {
			dst[i], err = s.Upper(ch)
		}
		if err != nil {
			return Win32Result{}, err
		}
	}
	return Win32Result{Value: int32(len(input))}, nil
}
