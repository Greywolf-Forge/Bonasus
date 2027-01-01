import builtins as _host_builtins
import csv as _host_csv
import inspect as _host_inspect
import os as _host_os
import pickle as _host_pickle
import string as _host_string
import struct as _struct
import types as _types
import time as _host_time

class _SavedUnicode(_Unicode):
    pass

class _SavedRecord:


    __slots__ = ('__dict__', '_pickle_type')

    def __getattr__(self, name):



        if not name.startswith('__'):
            cls = _record_class(*self._pickle_type)
            if cls is not None:
                for base in cls.__mro__[:-1]:
                    namespace = vars(base)
                    if name not in namespace:
                        continue
                    method = namespace[name]
                    if (type(method) is _types.FunctionType
                            and method.__module__ == base.__module__
                            and method.__qualname__.rpartition('.')[0] == base.__qualname__):
                        return _types.MethodType(method, self)
                    break
        raise AttributeError(name)

def _asset_declaration(module, name):


    if (type(module) is not str or type(name) is not str or not module.isascii()
            or not name.isascii() or not name.isidentifier()
            or not all(part.isidentifier() for part in module.split('.'))):
        return None
    source = sys.modules.get(module)
    if type(source) is not _types.ModuleType:
        return None
    cls = vars(source).get(name)
    if (type(cls) is not type or cls not in _asset_classes
            or cls.__module__ != module or cls.__name__ != name):
        return None
    return cls

def _record_class(module, name):
    cls = _asset_declaration(module, name)
    if cls is None or cls not in _classic_classes:
        return None
    for base in cls.__mro__[:-1]:
        if any(key in vars(base) for key in ('__slots__', '__getinitargs__', '__getstate__',
                                            '__setstate__', '__reduce__', '__reduce_ex__')):
            return None
    return cls

def _data_base(cls):


    if (type(cls) is not type or cls not in _asset_classes or cls in _classic_classes
            or _asset_declaration(cls.__module__, cls.__name__) is not cls):
        return None
    builtin = tuple(base for base in cls.__mro__ if base not in _asset_classes)
    if builtin not in ((object,), (int, object), (list, object), (dict, object)):
        return None
    for base in cls.__mro__:
        if base in builtin:
            continue
        if base not in _asset_classes:
            return None
        ns = vars(base)
        if any(key in ns for key in ('__slots__', '__getinitargs__', '__getnewargs__',
                                      '__getnewargs_ex__', '__getstate__', '__setstate__',
                                      '__reduce__', '__reduce_ex__', '__del__')):
            return None
        if '__dict__' in ns and type(ns['__dict__']) is not _types.GetSetDescriptorType:
            return None
    return builtin[0]

def _declared_method(cls, name):


    if (_types.MethodType not in _legacy_copy_reg.dispatch_table
            or type(name) not in (str, _NarrowText) or not name.isidentifier()
            or not name.isascii() or name.startswith('__') or _data_base(cls) is None):
        return None
    for base in cls.__mro__:
        if base not in _asset_classes:
            return None
        ns = vars(base)
        if name in ns:
            method = ns[name]
            if (type(method) is _types.FunctionType and method.__module__ == base.__module__
                    and method.__qualname__ == base.__qualname__ + '.' + name):
                return method
            break
    return None

def _saved_method_name(owner, function):
    if type(function) is not _types.FunctionType:
        return None
    name = function.__name__
    declared = _declared_method(type(owner), name)
    if declared is function:
        return name



    if declared is not None:


        module = function.__module__
        factory = _asset_declaration(module, function.__qualname__.partition('.')[0])
        if factory is None or vars(sys.modules[module]) is not function.__globals__:
            return None
        override = object.__getattribute__(owner, '__dict__').get(name)
        if (type(override) is _types.MethodType and override.__self__ is owner
                and override.__func__ is function):
            return name
    return None

def _record_fields(state, cls):
    if type(state) is not dict or cls is None:
        return False
    for key in state:
        if (type(key) not in (str, _NarrowText, _Unicode, _SavedUnicode)
                or key == '_pickle_type' or key.startswith('__')):
            return False

        for base in cls.__mro__:
            namespace = vars(base)
            if key in namespace:
                descriptor = type(namespace[key])
                if any('__set__' in vars(kind) or '__delete__' in vars(kind)
                       for kind in descriptor.__mro__):
                    return False
                break
    return True


class _StorageSymbol:

    __slots__ = ('tag',)
    def __init__(self, tag):
        self.tag = tag


class _StorageNode:
    __slots__ = ('base', 'cls', 'data', 'fields')
    def __init__(self, base, cls, data):
        self.base, self.cls, self.data, self.fields = base, cls, data, None


def _storage_node(symbol, args):
    bad = _host_pickle.UnpicklingError
    if type(symbol) is not _StorageSymbol or type(args) is not tuple:
        raise bad('expected a BTS storage description')
    if symbol.tag == ('__builtin__', 'set') and len(args) == 1 and type(args[0]) is list:
        return _StorageNode(set, None, args[0])
    if symbol.tag == ('__builtin__', 'getattr') and len(args) == 2:
        owner, name = args
        if type(owner) is not _StorageNode or _declared_method(owner.cls, name) is None:
            raise bad('invalid asset method reference')
        return _StorageNode(_types.MethodType, None, args)
    if (symbol.tag != ('copy_reg', '_reconstructor') or len(args) != 3
            or type(args[0]) is not _StorageSymbol or type(args[1]) is not _StorageSymbol):
        raise bad('unknown BTS storage description')
    cls = _asset_declaration(*args[0].tag)
    base = _data_base(cls)
    if (base is None or args[1].tag != ('__builtin__', base.__name__)
            or type(args[2]) is not (type(None) if base is object else base)):
        raise bad('asset record does not match the declared base')
    return _StorageNode(base, cls, args[2])


def _storage_graph(root):



    bad = _host_pickle.UnpicklingError
    memo = {}

    def key(value):
        if type(value) is tuple:
            for item in value:
                key(item)
        elif type(value) not in (int, bool, float, str, _NarrowText, _SavedUnicode, type(None)):
            cls = type(value)
            if (_data_base(cls) is not int or cls.__hash__ is not int.__hash__
                    or cls.__eq__ is not int.__eq__):
                raise bad('unsupported asset mapping key')
        return value

    def fill(dest, source):
        for k, v in source.items():
            dict.__setitem__(dest, key(visit(k)), visit(v))
        if dict.__len__(dest) != len(source):
            raise bad('duplicate asset mapping key')

    def visit(value):
        kind, ident = type(value), id(value)
        if ident in memo:
            return memo[ident]
        if kind is _StorageSymbol:
            raise bad('unexpected storage label in asset data')
        if kind is _StorageNode:
            base, cls, data = value.base, value.cls, value.data
            if base is _types.MethodType:
                receiver, name = data
                method = _declared_method(receiver.cls, name)
                if method is None:
                    raise bad('inactive method declaration')
                owner = visit(receiver)
                return memo.setdefault(ident, _types.MethodType(method, owner))
            if base is set:
                obj = memo[ident] = set()
                for item in data:
                    obj.add(key(visit(item)))
                return obj
            obj = memo[ident] = int.__new__(cls, data) if base is int else base.__new__(cls)
            if base is list:
                list.extend(obj, (visit(item) for item in data))
            elif base is dict:
                fill(obj, data)
            if value.fields is not None:
                fields = visit(value.fields)
                if not _record_fields(fields, cls):
                    raise bad('invalid materialized asset state')
                object.__getattribute__(obj, '__dict__').update(fields)
            return obj
        if kind is _SavedRecord:
            memo[ident] = value
            value.__dict__ = visit(value.__dict__)
        elif kind is list:
            result = memo[ident] = []
            result.extend(visit(item) for item in value)
            return result
        elif kind is dict:
            result = memo[ident] = {}
            fill(result, value)
            return result
        elif kind is tuple:
            return memo.setdefault(ident, tuple(visit(item) for item in value))
        return value

    return visit(root)


class _SaveReader(_host_pickle._Unpickler):
    _typed = False

    def load(self):
        self._states = {}
        result = super().load()
        if self.stack or self.metastack:
            raise _host_pickle.UnpicklingError('unbalanced BTS record')


        for node, cls, fields in self._states.values():
            if not _record_fields(fields, cls):
                raise _host_pickle.UnpicklingError('invalid final record state')
        return _storage_graph(result) if self._typed else result

    def symbol(self):
        lines = (self.readline(), self.readline())
        if not all(line.endswith(b'\n') and line.isascii() for line in lines):
            raise _host_pickle.UnpicklingError('invalid asset storage label')
        tag = tuple(line[:-1].decode('ascii') for line in lines)
        if (tag != ('copy_reg', '_reconstructor')
                and not (tag[0] == '__builtin__' and tag[1] in ('object', 'int', 'list', 'dict', 'set', 'getattr'))
                and _data_base(_asset_declaration(*tag)) is None):
            raise _host_pickle.UnpicklingError('undeclared asset storage label')
        self._typed = True
        self.append(_StorageSymbol(tag))

    def storage(self):
        if len(self.stack) < 2:
            raise _host_pickle.UnpicklingError('missing asset storage description')
        args = self.stack.pop()
        self.stack[-1] = _storage_node(self.stack[-1], args)

    def _decode_string(self, value):
        return _NarrowText(value)

    def bts_protocol(self):
        version = self.read(1)
        if len(version) != 1 or version[0] > 2:
            raise _host_pickle.UnpicklingError('expected a BTS pickle protocol')
        self.proto = version[0]

    def unicode0(self):
        super().load_unicode()
        text = self.stack[-1]


        if not text.isascii():
            text = text.encode('utf-16-le', 'surrogatepass').decode('utf-16-le', 'surrogatepass')
        self.stack[-1] = _SavedUnicode(text)

    def unicode1(self):
        super().load_binunicode()
        self.stack[-1] = _SavedUnicode(self.stack[-1])

    def record(self):
        if not self.metastack or self.pop_mark():
            raise _host_pickle.UnpicklingError('expected a plain record without arguments')
        lines = (self.readline(), self.readline())
        if not all(line.endswith(b'\n') and line.isascii() for line in lines):
            raise _host_pickle.UnpicklingError('invalid record identity')
        tag = tuple(line[:-1].decode('ascii') for line in lines)
        if _record_class(*tag) is None:
            raise _host_pickle.UnpicklingError('expected an active asset data record')
        value = _SavedRecord()
        value._pickle_type = tag
        self.append(value)

    def fields(self):
        if len(self.stack) < 2:
            raise _host_pickle.UnpicklingError('invalid record state')
        state = self.stack.pop()
        node = self.stack[-1]
        if id(node) in self._states:
            raise _host_pickle.UnpicklingError('repeated record state')
        if type(node) is _SavedRecord:
            cls = _record_class(*node._pickle_type)
        elif type(node) is _StorageNode and node.cls is not None and node.fields is None:
            cls = node.cls
        else:
            raise _host_pickle.UnpicklingError('invalid asset state receiver')
        if not _record_fields(state, cls):
            raise _host_pickle.UnpicklingError('invalid record state')
        if type(node) is _SavedRecord:
            node.__dict__ = state
        else:
            node.fields = state
        self._states[id(node)] = node, cls, state



    def list_item(self):
        if len(self.stack) < 2 or type(self.stack[-2]) is not list:
            raise _host_pickle.UnpicklingError('expected a BTS list')
        list.append(self.stack[-2], self.stack.pop())

    def list_items(self):
        if not self.metastack or not self.metastack[-1] or type(self.metastack[-1][-1]) is not list:
            raise _host_pickle.UnpicklingError('expected a BTS list')
        items = self.pop_mark()
        list.extend(self.stack[-1], items)

    def forbidden(self):
        raise _host_pickle.UnpicklingError('unsupported executable or non-BTS pickle opcode')




_SaveReader.dispatch = dict.fromkeys(_host_pickle._Unpickler.dispatch, _SaveReader.forbidden)
for _opcode in (b'(', b'.', b'0', b'1', b'2', b'I', b'J', b'K', b'L', b'M', b'N', b'F', b'G',
                b'S', b'T', b'U', b']', b'l', b'a', b'e', b')', b't', b'}', b'd', b's', b'u',
                b'g', b'h', b'j', b'p', b'q', b'r', b'\x80', b'\x85', b'\x86', b'\x87',
                b'\x88', b'\x89', b'\x8a', b'\x8b'):
    _SaveReader.dispatch[_opcode[0]] = _host_pickle._Unpickler.dispatch[_opcode[0]]
_SaveReader.dispatch[0x80] = _SaveReader.bts_protocol
_SaveReader.dispatch[ord('V')] = _SaveReader.unicode0
_SaveReader.dispatch[ord('X')] = _SaveReader.unicode1


_SaveReader.dispatch[ord('c')] = _SaveReader.symbol
_SaveReader.dispatch[ord('R')] = _SaveReader.storage
_SaveReader.dispatch[ord('i')] = _SaveReader.record
_SaveReader.dispatch[ord('b')] = _SaveReader.fields
_SaveReader.dispatch[ord('a')] = _SaveReader.list_item
_SaveReader.dispatch[ord('e')] = _SaveReader.list_items

def _bts_string_units(text):
    if str.isascii(text):
        return str.encode(text, 'ascii')
    raw = str.encode(text, 'utf-16-le', 'surrogatepass')
    return [v for v, in _struct.iter_unpack('<H', raw)]

def _bts_key_hash(key):


    kind = type(key)
    if kind in (bool, int) and -0x80000000 <= key <= 0x7fffffff:
        return (key if key != -1 else -2) & 0xffffffff
    if kind is bytes:
        units = key
    elif kind in (str, _NarrowText, _Unicode, _SavedUnicode):
        units = _bts_string_units(key)
    else:
        return None
    h = units[0] << 7 if units else 0
    for value in units:
        h = (1000003 * h ^ value) & 0xffffffff
    h ^= len(units)
    return 0xfffffffe if h == 0xffffffff else h

def _bts_saved_items(items):



    if len(items) < 2:
        return items
    def insert(table, entry):
        mask = len(table) - 1
        perturb = entry[0]
        slot = perturb & mask
        while table[slot] is not None:
            slot = (5 * slot + 1 + perturb) & mask
            perturb >>= 5
        table[slot] = entry

    table = [None] * 8
    for n, item in enumerate(items, 1):
        h = _bts_key_hash(item[0])
        if h is None:
            return items
        insert(table, (h, item))
        if n * 3 >= 2 * len(table):
            capacity = n * (2 if n > 50000 else 4)
            resized = [None] * (1 << capacity.bit_length())
            for entry in table:
                if entry is not None:
                    insert(resized, entry)
            table = resized
    return (entry[1] for entry in table if entry is not None)

class _SaveWriter(_host_pickle._Pickler):
    def __init__(self, file, protocol=0):
        if protocol is None:
            protocol = 0
        if protocol < 0:
            protocol = 2
        if protocol > 2:
            raise ValueError('BTS Python supports pickle protocols 0, 1 and 2')
        super().__init__(file, protocol)

    def _batch_setitems(self, items, *context):
        super()._batch_setitems(_bts_saved_items(items), *context)

    def save(self, value, save_persistent_id=True):
        cls = type(value)
        if cls in self.dispatch:
            return super().save(value, save_persistent_id)
        previous = self.memo.get(id(value))
        if previous is not None:
            self.write(self.get(previous[0]))
            return
        if cls is set:
            self.symbol('__builtin__', 'set')
            self.save((list(value),))
            self.write(b'R')
            self.memoize(value)
            return
        if cls is _types.MethodType:
            owner, function = value.__self__, value.__func__
            name = _saved_method_name(owner, function)
            if name is None:
                raise _host_pickle.PicklingError('unregistered method %s.%s on %s.%s' %
                        (function.__module__, function.__qualname__, type(owner).__module__, type(owner).__name__))
            self.symbol('__builtin__', 'getattr')
            self.save((owner, name))
            self.write(b'R')
            self.memoize(value)
            return
        base = _data_base(cls)
        if base is not None:
            self.data_object(value, cls, base)
            return
        if cls is _SavedRecord:
            tag = value._pickle_type
        elif type(cls) is type and cls in _classic_classes:
            tag = (cls.__module__, cls.__name__)
        else:
            raise _host_pickle.PicklingError('expected an asset data value, got %s.%s' %
                                              (cls.__module__, cls.__name__))
        declared = _record_class(*tag)
        if declared is None or (cls is not _SavedRecord and declared is not cls):
            raise _host_pickle.PicklingError('expected an active asset data record')
        state = object.__getattribute__(value, '__dict__')
        if not _record_fields(state, declared):
            raise _host_pickle.PicklingError('invalid record state')


        self.write(b'(i' + tag[0].encode('ascii') + b'\n' + tag[1].encode('ascii') + b'\n')
        self.memoize(value)
        self.save(state)
        self.write(b'b')

    def symbol(self, module, name):
        self.write(b'c' + module.encode('ascii') + b'\n' + name.encode('ascii') + b'\n')

    def data_object(self, value, cls, base):



        state = object.__getattribute__(value, '__dict__')
        if not _record_fields(state, cls):
            raise _host_pickle.PicklingError('invalid asset object fields')
        if base is list:
            storage = list(list.__iter__(value))
        elif base is dict:
            storage = dict.copy(value)
        elif base is int:
            storage = int.__index__(value)
        else:
            storage = None
        self.symbol('copy_reg', '_reconstructor')
        self.write(b'(')
        self.symbol(cls.__module__, cls.__name__)
        self.symbol('__builtin__', base.__name__)
        self.save(storage)
        self.write(b'tR')
        self.memoize(value)
        if state:
            self.save(state)
            self.write(b'b')

    unicode_escape = b'\\u%04x'

    def wide(self, value):
        if self.bin:
            return super().save_str(value)


        line = bytearray(b'V')
        for unit in _bts_string_units(value):
            if unit > 255 or unit in (10, 92):
                line.extend(self.unicode_escape % unit)
            else:
                line.append(unit)
        line.append(10)
        self.write(bytes(line))
        self.memoize(value)

    def narrow(self, value):
        if isinstance(value, str):
            try:
                raw = str.encode(value, 'latin1')
            except UnicodeEncodeError:
                return self.wide(value)
        else:
            raw = bytes(value)
        if not self.bin:
            self.write(b'S' + repr(raw)[1:].encode('ascii') + b'\n')
        elif len(raw) < 256:
            self.write(b'U' + bytes([len(raw)]) + raw)
        else:
            self.write(b'T' + _struct.pack('<I', len(raw)) + raw)
        self.memoize(value)

_SaveWriter.dispatch = {k: _host_pickle._Pickler.dispatch[k] for k in
                        (type(None), bool, int, float, tuple, list, dict)}
for _type in (str, bytes, _NarrowText):
    _SaveWriter.dispatch[_type] = _SaveWriter.narrow
for _type in (_Unicode, _SavedUnicode):
    _SaveWriter.dispatch[_type] = _SaveWriter.wide

def _pickle_bytes(value):
    if isinstance(value, str):
        return str.encode(value, 'latin1')
    if isinstance(value, (bytes, bytearray, memoryview)):
        return bytes(value)
    raise TypeError('expected a Python 2 byte string')

def _save_loads(value):
    return _SaveReader(io.BytesIO(_pickle_bytes(value))).load()

class _SaveInput:
    def __init__(self, file):
        self.file = file

    def read(self, n=-1):
        return _pickle_bytes(self.file.read(n))

    def readline(self):
        return _pickle_bytes(self.file.readline())

class _FileWriter(_SaveWriter):
    def __init__(self, file, protocol=0):
        if not isinstance(file, (io.RawIOBase, io.BufferedIOBase)):
            class TextSink:
                def write(self, data):
                    return file.write(_NarrowText(data))
            super().__init__(TextSink(), protocol)
        else:
            super().__init__(file, protocol)

class _FileReader(_SaveReader):
    def __init__(self, file):
        super().__init__(_SaveInput(file))

class _CFileWriter(_FileWriter):
    unicode_escape = b'\\u%04X'

    def memoize(self, value):


        if self.fast:
            return
        if type(value) is bytes and len(value) < 2:
            return
        if type(value) in (str, _NarrowText, _Unicode, _SavedUnicode):
            if not value or (len(value) == 1 and ord(value) <= 0xffff):
                return
        index = len(self.memo) + 1
        self.write(self.put(index))
        self.memo[id(value)] = index, value

def _pickle_library(name, writer):
    def dumps(value, protocol=0):
        out = io.BytesIO()
        writer(out, protocol).dump(value)
        return _NarrowText(out.getvalue())

    def dump(value, file, protocol=0):
        data = dumps(value, protocol)
        if isinstance(file, (io.RawIOBase, io.BufferedIOBase)):
            file.write(_pickle_bytes(data))
        else:
            file.write(data)

    module = _types.ModuleType(name)
    module.loads = _save_loads
    module.dumps = dumps
    module.load = lambda file: _FileReader(file).load()
    module.dump = dump
    module.Pickler = writer
    module.Unpickler = _FileReader
    module.PicklingError = _host_pickle.PicklingError
    module.UnpicklingError = _host_pickle.UnpicklingError
    module.HIGHEST_PROTOCOL = 2
    return module



def _string_split(s, sep=None, maxsplit=-1):
    if type(s) is bytes and isinstance(sep, str):
        if isinstance(sep, _NarrowText):
            sep = str.encode(sep, 'latin_1')
        else:
            s = s.decode('ascii')
    elif type(s) in (str, _Unicode, _SavedUnicode) and isinstance(sep, (bytes, _NarrowText)):
        sep = sep.decode('ascii')
    return s.split(sep, maxsplit)



def _string_maketrans(source, target):
    def narrow(value):
        if isinstance(value, bytes):
            return value
        if isinstance(value, str):
            return str.encode(value, 'latin_1')
        raise TypeError("maketrans requires strings")
    table = bytes.maketrans(narrow(source), narrow(target))
    if isinstance(source, bytes) and isinstance(target, bytes):
        return table
    return _NarrowText(table)



def _string_zfill(x, width):
    if not isinstance(x, (str, bytes)):
        x = repr(x)
    padded = x.zfill(width)
    if isinstance(x, _NarrowText):
        return _NarrowText(padded.encode('latin_1'))
    if isinstance(x, _Unicode):
        return _Unicode(padded)
    return padded

_legacy_string = _types.ModuleType('string')
_legacy_string.__dict__.update(vars(_host_string))
_legacy_string.split = _legacy_string.splitfields = _string_split
_legacy_string.maketrans = _string_maketrans
_legacy_string.zfill = _string_zfill
_legacy_string.__all__ = [*_host_string.__all__, 'split', 'splitfields', 'maketrans', 'zfill']



class _AssetTime(_types.ModuleType):
    def __getattr__(self, name):
        if name == '__all__':
            return tuple(k for k in vars(_host_time) if not k.startswith('_')) + ('clock',)
        return getattr(_host_time, name)

    def __dir__(self):
        return sorted(set(vars(self)) | set(dir(_host_time)))

_legacy_time = _AssetTime('time', _host_time.__doc__)
_legacy_time.__spec__ = _host_time.__spec__
_legacy_time.__loader__ = _host_time.__loader__
_legacy_time.__package__ = _host_time.__package__

_legacy_inspect = _types.ModuleType('inspect')
_legacy_inspect.__dict__.update(vars(_host_inspect))

def _getargspec(func):
    if isinstance(func, _types.MethodType):
        func = func.__func__
    if not isinstance(func, _types.FunctionType):
        raise TypeError("arg is not a Python function")
    spec = _host_inspect.getfullargspec(func)
    if spec.kwonlyargs or spec.annotations:
        raise ValueError("Python 2 argument spec cannot represent this signature")
    return spec.args, spec.varargs, spec.varkw, spec.defaults

_legacy_inspect.getargspec = _getargspec



def _buffer_bytes(value):
    if isinstance(value, _Unicode):
        return str.encode(value, _asset_encoding)
    if isinstance(value, str):
        return str.encode(value, 'latin_1')
    return memoryview(value).tobytes()


class _StringBuffer:
    def __init__(self, value):
        self._data = io.BytesIO(_buffer_bytes(value))

    @property
    def closed(self):
        return self._data.closed

    def close(self):
        self._data.close()

    def flush(self):
        self._data.flush()

    def isatty(self):
        return False

    def tell(self):
        return self._data.tell()

    def seek(self, pos, whence=0):
        self._data.seek(pos, whence)

    def reset(self):
        self.seek(0)

    def truncate(self, pos=-1):
        self._data.truncate(self.tell() if pos < 0 else pos)
        self.seek(0, 2)

    def getvalue(self, use_pos=False):
        data = self._data.getvalue()
        return _NarrowText(data[:self.tell()] if use_pos else data)

    def read(self, size=-1):
        return _NarrowText(self._data.read(size))

    def readline(self, size=-1):
        return _NarrowText(self._data.readline(size))

    def readlines(self, hint=-1):
        return [_NarrowText(line) for line in self._data.readlines(hint)]

    def __iter__(self):
        return self

    def __next__(self):
        return _NarrowText(next(self._data))

    next = __next__


class _StringInput(_StringBuffer):
    pass


class _StringOutput(_StringBuffer):
    def __init__(self):
        super().__init__(b'')
        self.softspace = 0

    def write(self, text):
        self._data.write(_buffer_bytes(text))

    def writelines(self, lines):
        for text in lines:
            self.write(text)


_legacy_cstringio = _types.ModuleType('cStringIO')
_legacy_cstringio.InputType = _StringInput
_legacy_cstringio.OutputType = _StringOutput
_legacy_cstringio.StringIO = lambda *args: _StringInput(*args) if args else _StringOutput()


class _CSVReader:


    def __init__(self, source, *args, **kwargs):
        def lines(iterator):
            for value in iterator:
                data = _buffer_bytes(value)
                if b'\0' in data:
                    raise _host_csv.Error("line contains NULL byte")
                yield data.decode('latin_1')
        self._rows = _host_csv.reader(lines(iter(source)), *args, **kwargs)

    @property
    def line_num(self):
        return self._rows.line_num

    @property
    def dialect(self):
        return self._rows.dialect

    def __iter__(self):
        return self

    def __next__(self):
        return [_NarrowText(value.encode('latin_1')) if isinstance(value, str) else value
                for value in next(self._rows)]

    next = __next__


_legacy_csv = _types.ModuleType('csv')
_legacy_csv.__dict__.update(vars(_host_csv))
_legacy_csv.reader = _CSVReader




_legacy_copy_reg = _types.ModuleType('copy_reg')
_legacy_copy_reg.dispatch_table = {}

def _copy_constructor(obj):
    if not callable(obj):
        raise TypeError("constructors must be callable")

def _copy_register(ob_type, pickle_function, constructor_ob=None):
    if type(ob_type) is type and ob_type in _classic_classes:
        raise TypeError("copy_reg is not intended for use with classes")
    if not callable(pickle_function):
        raise TypeError("reduction functions must be callable")
    _legacy_copy_reg.dispatch_table[ob_type] = pickle_function
    if constructor_ob is not None:
        _copy_constructor(constructor_ob)

_legacy_copy_reg.pickle = _copy_register
_legacy_copy_reg.constructor = _copy_constructor
_legacy_copy_reg.__all__ = ['pickle', 'constructor']



_legacy_types = _types.ModuleType('types')
_legacy_types.__dict__.update(vars(_types))
_legacy_types.ListType = list
_legacy_types.TupleType = tuple
_legacy_types.StringTypes = (str, bytes, _Unicode)
_legacy_types.__all__ = [*_types.__all__, 'ListType', 'TupleType', 'StringTypes']



_asset_os = _types.ModuleType('os')
_asset_os.__dict__.update(vars(_host_os))


_asset_os.linesep = '\r\n'
_asset_os.path = _types.ModuleType('os.path')
_asset_os.path.__dict__.update(vars(_host_os.path))

def _path_probe(probe):
    def check(path, *args, **kwargs):
        return probe(_asset_filename(path), *args, **kwargs)
    return check

for _predicate in ('isfile', 'isdir', 'exists', 'lexists', 'islink'):
    setattr(_asset_os.path, _predicate, _path_probe(getattr(_host_os.path, _predicate)))



for _operation in ('mkdir', 'makedirs', 'remove', 'unlink', 'rmdir', 'stat', 'lstat', 'access'):
    setattr(_asset_os, _operation, _path_probe(getattr(_host_os, _operation)))




_registry_documents = None
_registry_hkcu = 0x80000001
_registry_paths = frozenset((
    r'software\microsoft\windows\currentversion\explorer\shell folders',
    r'software\microsoft\windows\currentversion\explorer\user shell folders',
))


def _bind_registry_documents(documents):
    global _registry_documents
    if documents is not None and (not isinstance(documents, str) or isinstance(documents, _NarrowText)):
        raise TypeError('Documents binding must be decoded Unicode or None')
    _registry_documents = _Unicode(documents) if documents else None


class _RegistryKey:
    __slots__ = ('_path', '_documents', '_closed')

    def __init__(self, path, documents):
        self._path = path
        self._documents = documents
        self._closed = False

    def Close(self):
        self._closed = True
        self._documents = None

    def __bool__(self):
        return not self._closed


def _registry_text(value, parameter):
    if value is None:
        return ''
    if isinstance(value, bytes):
        value = value.decode('ascii')
    if not isinstance(value, str) or '\0' in value:
        raise TypeError(parameter + ' must be a string without NUL or None')
    return str(value)


def _registry_path(key):
    if isinstance(key, _RegistryKey):
        if key._closed:
            raise _WindowsError(6, 'Invalid registry handle')
        return key._path
    if isinstance(key, int):
        if key in (_registry_hkcu, _registry_hkcu - (1 << 32)):
            return ''
        raise _WindowsError(6, 'Invalid registry handle')
    raise TypeError('Expected a registry handle')


def _registry_open(key, sub_key, reserved=0, access=0x20019, /):
    sub_key = _registry_text(sub_key, 'sub_key')
    if not isinstance(reserved, int) or not isinstance(access, int):
        raise TypeError('Registry options must be integers')
    if reserved != 0:
        raise _WindowsError(87, 'Reserved registry option must be zero')
    if access not in (0x20019, 1):
        raise _WindowsError(5, 'Registry adapter is read-only')
    parent = _registry_path(key)
    path = (parent + '\\' + sub_key if parent and sub_key else parent or sub_key).lower()
    if path and path not in _registry_paths:
        raise _WindowsError(2, 'Registry key not found')
    documents = key._documents if isinstance(key, _RegistryKey) else _registry_documents
    return _RegistryKey(path, documents)


def _registry_query(key, value_name, /):
    name = _registry_text(value_name, 'value_name')
    path = _registry_path(key)
    if path not in _registry_paths or name.lower() != 'personal' or key._documents is None:
        raise _WindowsError(2, 'Registry value not found')
    return (_Unicode(key._documents), 1)


_legacy_winreg = _types.ModuleType('_winreg')
_legacy_winreg.HKEY_CURRENT_USER = _registry_hkcu
_legacy_winreg.KEY_READ = 0x20019
_legacy_winreg.KEY_QUERY_VALUE = 1
_legacy_winreg.REG_SZ = 1
_legacy_winreg.REG_EXPAND_SZ = 2
_legacy_winreg.error = _WindowsError
_legacy_winreg.OpenKey = _registry_open
_legacy_winreg.OpenKeyEx = _registry_open
_legacy_winreg.QueryValueEx = _registry_query



class _InputApp:
    def MainLoop(self):
        return 0


_wx_keys = {8: 'BACKSPACE', 9: 'TAB', 13: 'RETURN', 27: 'ESCAPE', 32: 'SPACE',
            127: 'DELETE', 310: 'PAUSE', 312: 'PGUP', 313: 'PGDN',
            314: 'END', 315: 'HOME', 316: 'LEFT', 317: 'UP',
            318: 'RIGHT', 319: 'DOWN', 324: 'INSERT'}
_wx_keys.update((code, chr(code)) for code in (*range(48, 58), *range(65, 91)))
_wx_keys.update((code + 339, 'F%d' % code) for code in range(1, 13))


def _wx_key_down(code):
    modifier = {306: 4, 307: 1, 308: 2}.get(code)
    if modifier:
        return _input_key_down(0, modifier)
    import CvPythonExtensions as target
    return _input_key_down(int(getattr(target.InputTypes, 'KB_' + _wx_keys[code])), 0)


_wx_core = _types.ModuleType('_core')
_wx_core.App = _InputApp
_wx_misc = _types.ModuleType('_misc')
_wx_misc.GetKeyState = _wx_key_down
_wx_misc.LaunchDefaultBrowser = lambda url: False

_asset_libraries = {'_core': _wx_core, '_misc': _wx_misc, 'pickle': _pickle_library('pickle', _FileWriter),
                    'cPickle': _pickle_library('cPickle', _CFileWriter),
                    'cStringIO': _legacy_cstringio, 'csv': _legacy_csv,
                    'copy_reg': _legacy_copy_reg, 'inspect': _legacy_inspect,
                    'string': _legacy_string, 'time': _legacy_time, 'types': _legacy_types,
                    'ConfigParser': None, 'xmllib': None, 'sets': None, '_winreg': _legacy_winreg}
_asset_imports = {}

class _AssetSys(_types.ModuleType):

    maxint = (1 << 31) - 1


    def __getattr__(self, name):
        return getattr(sys, name)

    def __setattr__(self, name, value):
        if name == 'maxint':
            return super().__setattr__(name, value)
        setattr(sys, name, value)

    def getdefaultencoding(self):
        return _asset_encoding

    setdefaultencoding = staticmethod(_set_asset_encoding)


_asset_sys = _AssetSys('sys')


def _game_import(name, globals=None, locals=None, fromlist=(), level=0):
    if level == 0 and name == 'sys' and sys.modules.get('sys') is sys:
        return _asset_sys
    if level == 0 and name in ('os', 'os.path') and sys.modules.get('os') is _host_os and sys.modules.get('os.path') is _host_os.path:
        return _asset_os.path if name == 'os.path' and fromlist else _asset_os
    if level != 0 or name not in _asset_libraries:
        return _host_builtins.__import__(name, globals, locals, fromlist, level)
    if name == 'types' and sys.modules.get(name) is not _types:
        return _host_builtins.__import__(name, globals, locals, fromlist, level)
    if name == 'time':
        module = sys.modules.get(name)
        if (module is not _host_time or type(module) is not _types.ModuleType
                or module.__spec__ is None
                or module.__spec__.loader is not importlib.machinery.BuiltinImporter
                or 'clock' in vars(module) or '__getattr__' in vars(module)):
            return _host_builtins.__import__(name, globals, locals, fromlist, level)
    if name in _asset_imports:
        return _asset_imports[name]


    finder = next((f for f in sys.meta_path if isinstance(f, Finder)), None)
    spec = finder.find_spec(name) if finder is not None else None



    if spec is not None and _host_os.path.splitext(_host_os.path.basename(spec.origin))[0] != name:
        spec = None
    if spec is None:
        module = _asset_libraries[name]
        if name in ('ConfigParser', 'xmllib', 'sets'):
            module = _types.ModuleType(name)
            module.basestring = _legacy_types.StringTypes


            _asset_imports[name] = module
            try:
                if name == 'sets':
                    source = _sets_source
                else:
                    source = _configparser_source if name == 'ConfigParser' else _xmllib_source
                execute(module, 'bts-stdlib/' + name + '.py', source)
            except BaseException:
                _asset_imports.pop(name, None)
                raise
        if name == 'time':
            module.clock = _x5_windows_clock
        _asset_imports[name] = module
        return module
    module = importlib.util.module_from_spec(spec)
    previous = sys.modules.get(name)
    _asset_imports[name] = module
    if name != '_winreg':
        sys.modules[name] = module
    try:
        spec.loader.exec_module(module)
    except BaseException:
        _asset_imports.pop(name, None)
        if name != '_winreg':
            if previous is None:
                sys.modules.pop(name, None)
            else:
                sys.modules[name] = previous
        raise
    if name == 'string':
        sys.modules[name] = _host_string
    elif name == 'time':
        sys.modules[name] = _host_time
    elif name == 'types':
        sys.modules[name] = _types
    return module

def saved_python_state(loading, payload):
    app = sdk_module('CvAppInterface', True)
    if app is None:
        raise ImportError('CvAppInterface')
    if loading:
        if payload:
            app.onLoad((_NarrowText(payload),))
        return b''
    return _pickle_bytes(app.onSave())
