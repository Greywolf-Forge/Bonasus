import ast
import builtins
import codecs
import weakref
import unicodedata
import importlib.abc
import importlib.util
import io
import itertools
import operator
import struct
import re
import sys
import tokenize
import types

_native_open = builtins.open

def _statement_heads(source, tokens, position, keywords):
    statement_start = True
    if_condition = None
    depth = 0
    previous = None
    ignored = (tokenize.INDENT, tokenize.DEDENT, tokenize.NL, tokenize.COMMENT)
    for index, token in enumerate(tokens):
        if token.type == tokenize.NEWLINE or (
                depth == 0 and token.type == tokenize.OP and token.string == ';'):
            statement_start = True
            if_condition, previous, depth = None, None, 0
            continue
        if token.type in ignored:
            continue
        at_start, statement_start = statement_start, False
        if at_start and token.type == tokenize.NAME and token.string in ('if', 'elif', 'else'):
            if_condition = position(token.end), token.string
        inline_if = False
        if (token.type == tokenize.NAME and token.string in keywords
                and if_condition is not None and depth == 0
                and previous is not None and previous.type == tokenize.OP
                and previous.string == ':'):


            offset, keyword = if_condition
            condition = source[offset:position(previous.start)].strip()
            if keyword == 'else':
                inline_if = not condition
            else:
                try:
                    ast.parse(condition, mode='eval')
                except SyntaxError:
                    pass
                else:
                    inline_if = True
        if token.type == tokenize.OP:
            if token.string in ('(', '[', '{'):
                depth += 1
            elif token.string in (')', ']', '}'):
                depth -= 1
        previous = token
        if (at_start or inline_if) and token.type == tokenize.NAME and token.string in keywords:
            yield index, token

def _simple_statements(source):
    if 'print' not in source and 'exec' not in source:
        return source




    tokens = list(tokenize.generate_tokens(io.StringIO(source).readline))
    offsets = [0]
    for line in io.StringIO(source):
        offsets.append(offsets[-1] + len(line))

    def position(where):
        return offsets[where[0] - 1] + where[1]

    edits = []
    for index, token in _statement_heads(source, tokens, position, ('print', 'exec')):
        after = position(token.end)
        if after < len(source) and not (source[after].isspace() or source[after] in "(;\"'"):
            continue
        body = []
        for end in range(index + 1, len(tokens)):
            part = tokens[end]
            if part.type in (tokenize.NEWLINE, tokenize.ENDMARKER) or (
                    part.type == tokenize.OP and part.string == ';'):
                break
            if part.type not in (tokenize.COMMENT, tokenize.NL):
                body.append(part)
        if token.string == 'exec':


            if not body or body[0].string in ('(', '='):
                continue
            level = 0
            for part in body:
                if part.string in ('(', '[', '{'):
                    level += 1
                elif part.string in (')', ']', '}'):
                    level -= 1
                elif level == 0 and part.string == 'in':
                    edits.append((position(part.start), position(part.end), ','))
                    break
            edits.append((after, after, '('))
            end = position(body[-1].end)
            edits.append((end, end, ')'))
            continue
        if body and body[0].type == tokenize.OP and body[0].string == '>>':
            raise SyntaxError('bts24 print redirection unsupported')
        edits.append((position(token.start), after, 'print('))
        if body and body[-1].type == tokenize.OP and body[-1].string == ',':
            if len(body) == 1:
                raise SyntaxError('bts24 print trailing comma requires an expression')
            last = body[-1]
            edits.append((position(last.start), position(last.end), ", end=' ')"))
        else:
            end = position(body[-1].end) if body else after
            edits.append((end, end, ')'))
    for first, last, replacement in sorted(edits, reverse=True):
        source = source[:first] + replacement + source[last:]
    return source


def _tuple_parameters(source):



    unpack = {}
    if not re.search(r'\b(?:def\s+\w+\s*\(|lambda\b)[^():]*\(', source):
        return source, unpack
    tokens = [t for t in tokenize.generate_tokens(io.StringIO(source).readline)
              if t.type not in (tokenize.NL, tokenize.COMMENT)]
    names = {unicodedata.normalize('NFKC', t.string) for t in tokens if t.type == tokenize.NAME}
    offsets = [0]
    for line in io.StringIO(source):
        offsets.append(offsets[-1] + len(line))
    def position(where):
        return offsets[where[0] - 1] + where[1]

    edits = []
    serial = itertools.count()
    for i, token in enumerate(tokens):
        if token.string == 'def' and i+2 < len(tokens) and tokens[i+2].string == '(':
            first = i+3
        elif token.string == 'lambda':
            first = i+1
        else:
            continue
        level, parameter, start, nested = 1, True, None, 0
        for j in range(first, len(tokens)):
            part = tokens[j]
            if level == 1:
                if part.string == 'lambda':
                    nested += 1
                elif part.string == ':':
                    if not nested:
                        break
                    nested -= 1
            if level == 1 and parameter and not nested and part.string == '(':
                start = position(part.start)
            if part.string in ('(', '[', '{'):
                level += 1
            elif part.string in (')', ']', '}'):
                level -= 1
                if level == 0:
                    break
                if level == 1 and start is not None:
                    end = position(part.end)
                    target = source[start:end]
                    name = '_x5_arg_' + str(next(serial))
                    while name in names:
                        name = '_x5_arg_' + str(next(serial))
                    assignment = ast.parse(target + ' = ' + name).body[0]
                    if any(not isinstance(node, (ast.Name, ast.Tuple, ast.Store))
                           for node in ast.walk(assignment.targets[0])):
                        raise SyntaxError('invalid Python 2 parameter target')
                    unpack[name] = assignment
                    edits.append((start, end, name + '\\\n' * target.count('\n')))
                    start = None
            parameter = level == 1 and part.string == ','

    for start, end, replacement in sorted(edits, reverse=True):
        source = source[:start] + replacement + source[end:]
    return source, unpack


def _unpack_parameters(tree, unpack):
    for node in ast.walk(tree):
        if not isinstance(node, (ast.FunctionDef, ast.Lambda)):
            continue
        assignments = [ast.increment_lineno(unpack[arg.arg], arg.lineno - 1)
                       for arg in node.args.args if arg.arg in unpack]
        if not assignments:
            continue
        if isinstance(node, ast.FunctionDef):
            index = 1 if ast.get_docstring(node, clean=False) is not None else 0
            node.body[index:index] = assignments
        else:



            clauses = [ast.comprehension(target=a.targets[0],
                           iter=ast.Tuple(elts=[a.value], ctx=ast.Load()),
                           ifs=[], is_async=0) for a in assignments]
            result = ast.ListComp(elt=node.body, generators=clauses)
            node.body = ast.copy_location(ast.Subscript(
                value=result, slice=ast.Constant(0), ctx=ast.Load()), node.body)


def _except_bindings(source, reserved_names=()):
    if 'except' not in source:
        return source




    tokens = list(tokenize.generate_tokens(io.StringIO(source).readline))
    names = {unicodedata.normalize('NFKC', token.string)
             for token in tokens if token.type == tokenize.NAME}
    names.update(unicodedata.normalize('NFKC', name) for name in reserved_names
                 if isinstance(name, str))
    offsets = [0]
    for line in io.StringIO(source):
        offsets.append(offsets[-1] + len(line))

    def position(where):
        return offsets[where[0] - 1] + where[1]

    def target_allowed(target):
        return (isinstance(target, ast.Name)
                or isinstance(target, (ast.Tuple, ast.List))
                and all(target_allowed(item) for item in target.elts))

    edits = []
    serial = 0
    for index, token in enumerate(tokens):
        if token.type != tokenize.NAME or token.string != 'except':
            continue
        depth, commas, colon, modern = 0, [], None, False
        for end in range(index + 1, len(tokens)):
            part = tokens[end]
            if part.type in (tokenize.NEWLINE, tokenize.ENDMARKER):
                break
            if part.type == tokenize.OP:
                if part.string in '([{':
                    depth += 1
                elif part.string in ')]}':
                    depth -= 1
                elif not depth and part.string == ',':
                    commas.append(part)
                elif not depth and part.string == ':':
                    colon = end
                    break
            elif not depth and part.type == tokenize.NAME and part.string == 'as':
                modern = True
        if not commas:
            continue
        if len(commas) != 1 or colon is None or modern:
            raise SyntaxError('bts24 unsupported exception binding header')
        boundary = tokens[colon]
        target_tokens = tokens[tokens.index(commas[0]) + 1:colon]
        target_text = tokenize.untokenize((part.type, part.string) for part in target_tokens
                                         if part.type not in (tokenize.COMMENT, tokenize.NL)).strip()
        assignment = ast.parse(target_text + ' = None')
        if (len(assignment.body) != 1 or not isinstance(assignment.body[0], ast.Assign)
                or len(assignment.body[0].targets) != 1
                or not target_allowed(assignment.body[0].targets[0])):
            raise SyntaxError('bts24 exception target requires names or tuple/list unpack')
        target = assignment.body[0].targets[0]
        while True:
            temporary = '_x5_exception_' + str(serial)
            serial += 1
            if temporary not in names:
                names.add(temporary)
                break
        value = temporary + ('.args' if isinstance(target, (ast.Tuple, ast.List)) else '')
        binding = ast.unparse(target) + ' = ' + value
        edits.append((position(commas[0].start), position(boundary.start), ' as ' + temporary))
        after = colon + 1
        while tokens[after].type in (tokenize.COMMENT, tokenize.NL):
            after += 1
        if tokens[after].type == tokenize.NEWLINE:
            after += 1
            while tokens[after].type in (tokenize.COMMENT, tokenize.NL):
                after += 1
            if tokens[after].type != tokenize.INDENT:
                raise SyntaxError('bts24 exception handler requires a suite')
            indentation = tokens[after].string
            at = position(tokens[after].end)
            edits.append((at, at, binding + '\n' + indentation))
        else:
            at = position(boundary.end)
            edits.append((at, at, ' ' + binding + ';'))
    for first, last, replacement in sorted(edits, reverse=True):
        source = source[:first] + replacement + source[last:]
    return source


def _raise_value(exception, value):


    if issubclass(type(exception), BaseException):
        if value is not None:
            raise TypeError('instance exception may not have a separate value')
        result = exception
    else:
        if type(exception) is not type or not issubclass(exception, BaseException):
            raise NotImplementedError('bts24 old raise requires an ordinary exception class or instance')
        if issubclass(type(value), exception):
            result = value
        else:
            if issubclass(type(value), tuple) and type(value) is not tuple:
                raise NotImplementedError('bts24 old raise tuple subclasses unsupported')
            arguments = () if value is None else value if type(value) is tuple else (value,)
            result = exception(*arguments)
            if not issubclass(type(result), exception):
                raise NotImplementedError('bts24 old raise constructor returned a foreign instance')
    if type(type(result)) is not type:
        raise NotImplementedError('bts24 old raise custom metaclasses unsupported')
    if (any(BaseException.__dict__[field].__get__(result) is not None
            for field in ('__traceback__', '__cause__', '__context__'))
            or BaseException.__suppress_context__.__get__(result)):
        raise NotImplementedError('bts24 old raise traceback/history reuse unsupported')
    return result


def _raise_statements(source, reserved_names=(), runtime_helpers=None):
    if 'raise' not in source:
        return source
    tokens = list(tokenize.generate_tokens(io.StringIO(source).readline))
    names = {unicodedata.normalize('NFKC', token.string)
             for token in tokens if token.type == tokenize.NAME}
    for group in (reserved_names, vars(builtins), runtime_helpers or ()):
        names.update(unicodedata.normalize('NFKC', name) for name in group
                     if isinstance(name, str))
    offsets = [0]
    for line in io.StringIO(source):
        offsets.append(offsets[-1] + len(line))

    def position(where):
        return offsets[where[0] - 1] + where[1]

    edits, helper_name = [], None
    for index, token in _statement_heads(source, tokens, position, ('raise',)):
        depth, commas, body, semicolon, top_lambda = 0, [], [], False, False
        for end in range(index + 1, len(tokens)):
            part = tokens[end]
            if part.type in (tokenize.NEWLINE, tokenize.ENDMARKER):
                break
            if part.type in (tokenize.COMMENT, tokenize.NL):
                continue
            if not depth and part.type == tokenize.OP and part.string == ';':
                semicolon = True
                break
            body.append(part)
            if part.type == tokenize.OP:
                if part.string in '([{':
                    depth += 1
                elif part.string in ')]}':
                    depth -= 1
                elif not depth and part.string == ',':
                    commas.append(part)
            elif not depth and part.type == tokenize.NAME and part.string == 'lambda':
                top_lambda = True
        if not commas:
            continue
        if len(commas) != 1 or semicolon or top_lambda:
            raise SyntaxError('bts24 old raise requires two operands without traceback, semicolon or bare lambda')
        separator = commas[0]
        if body[0] is separator or body[-1] is separator:
            raise SyntaxError('bts24 old raise requires two nonempty operands')
        finish = position(body[-1].end)
        operands = (source[position(token.end):position(separator.start)],
                    source[position(separator.end):finish])


        for operand in operands:
            ast.parse('(' + operand + '\n)', mode='eval')
        if helper_name is None:
            serial = 0
            while '_x5_raise_value_' + str(serial) in names:
                serial += 1
            helper_name = '_x5_raise_value_' + str(serial)
            names.add(helper_name)
        edits.append((position(token.start), position(token.end), 'raise ' + helper_name + '('))
        edits.append((finish, finish, ')'))
    for first, last, replacement in sorted(edits, reverse=True):
        source = source[:first] + replacement + source[last:]
    if helper_name is not None and runtime_helpers is not None:
        runtime_helpers[helper_name] = _raise_value
    return source


def _multiline_string_rows(lines):
    shadow = []
    for line in lines:
        indent = re.match(r'[ \t]*', line).group()
        shadow.append(indent.expandtabs(8) + line[len(indent):])
    protected = set()
    for token in tokenize.generate_tokens(io.StringIO(''.join(shadow)).readline):
        if token.type == tokenize.STRING and token.end[0] > token.start[0]:
            protected.update(range(token.start[0] + 1, token.end[0] + 1))
    return protected


def normalize_indentation(text):
    if "\t" not in text:
        return text
    lines = list(io.StringIO(text))
    protected = _multiline_string_rows(lines)
    for number, line in enumerate(lines, 1):
        if number not in protected:
            indent = re.match(r"[ \t]*", line).group()
            lines[number-1] = indent.expandtabs(8) + line[len(indent):]
    return "".join(lines)


def _legacy_has_key(receiver):
    try:
        return getattr(receiver, 'has_key')
    except AttributeError:
        if type(receiver) is types.MappingProxyType:
            return receiver.__contains__
        if not isinstance(receiver, dict):
            raise



        return dict.__contains__.__get__(receiver)


class _DictIterator:

    __slots__ = ('_iterator',)

    def __init__(self, iterable):
        self._iterator = iter(iterable)

    def __iter__(self):
        return self

    def __next__(self):
        return next(self._iterator)

    next = __next__


_DICT_LISTS = {'keys': dict.keys, 'values': dict.values, 'items': dict.items}
_DICT_ITERATORS = {'iterkeys': dict.keys, 'itervalues': dict.values, 'iteritems': dict.items}


def _legacy_dict_attribute(receiver, name):
    if name == 'has_key':
        return _legacy_has_key(receiver)
    if name in _DICT_ITERATORS:


        if type(receiver) is types.MappingProxyType:
            view = getattr(receiver, _DICT_ITERATORS[name].__name__)
            return lambda: _DictIterator(view())
        if type(receiver) is not dict:
            try:
                return getattr(receiver, name)
            except AttributeError:


                if (not isinstance(receiver, dict)
                        or any(name in cls.__dict__ for cls in type(receiver).__mro__)):
                    raise
        factory = _DICT_ITERATORS[name]
        def iterator():
            return _DictIterator(factory(receiver))
        return iterator
    method = getattr(receiver, name)
    native = (type(method) is types.BuiltinMethodType
              and isinstance(method.__self__, (dict, types.MappingProxyType))
              and method.__name__ in _DICT_LISTS)
    if not native and not any(method is builtin for builtin in _DICT_LISTS.values()):
        return method


    def snapshot(*args, **kwargs):
        return list(method(*args, **kwargs))
    return snapshot


def _legacy_range(*args):
    return list(range(*args))


def _legacy_map(function, first, /, *others):

    if not others:
        return list(first) if function is None else [function(x) for x in first]
    rows = itertools.zip_longest(first, *others)
    return list(rows) if function is None else [function(*args) for args in rows]


def _classic_div(a, b):
    ta, tb = type(a), type(b)
    left, right = getattr(ta, "__div__", None), getattr(tb, "__rdiv__", None)
    reflected_first = ta is not tb and issubclass(tb, ta) and right is not getattr(ta, "__rdiv__", None)
    operations = ((right,b,a),(left,a,b)) if reflected_first else ((left,a,b),(right,b,a))
    for method, obj, other in operations:
        if method is not None:
            value = method(obj, other)
            if value is not NotImplemented:
                return value
    if isinstance(a, int) and isinstance(b, int):
        return int.__floordiv__(a, b)
    if isinstance(a, (int, float, complex)) and isinstance(b, (int, float, complex)):
        return a / b
    raise TypeError("unsupported operands for classic division")


def _inplace_div(a, b):
    method = getattr(type(a), "__idiv__", None)
    if method is not None:
        value = method(a, b)
        if value is not NotImplemented:
            return value
    return _classic_div(a, b)


class _ClassicDivision(ast.NodeTransformer):
    def visit_BinOp(self, node):
        self.generic_visit(node)
        if isinstance(node.op, ast.Div):
            name = ast.copy_location(ast.Name("_x5.div", ast.Load()), node)
            return ast.copy_location(ast.Call(name, [node.left, node.right], []), node)
        return node

    def visit_AugAssign(self, node):
        self.generic_visit(node)
        if not isinstance(node.op, ast.Div):
            return node
        target = node.target
        prepare = []
        def temporary(name, value):
            key = "_x5.div." + name
            prepare.append(ast.Assign([ast.Name(key, ast.Store())], value))
            return ast.Name(key, ast.Load())
        if isinstance(target, ast.Name):
            read = ast.Name(target.id, ast.Load())
        elif isinstance(target, ast.Attribute):
            obj = temporary("object", target.value)
            read = ast.Attribute(obj, target.attr, ast.Load())
            target = ast.Attribute(obj, target.attr, ast.Store())
        elif isinstance(target, ast.Subscript):
            obj = temporary("object", target.value)
            idx = target.slice
            def expression(index):
                if isinstance(index, ast.Slice):
                    return ast.Call(ast.Name("_x5.slice", ast.Load()), [part if part is not None else ast.Constant(None) for part in (index.lower,index.upper,index.step)], [])
                if isinstance(index, ast.Tuple):
                    return ast.Tuple([expression(item) for item in index.elts], ast.Load())
                return index
            index = temporary("index", expression(idx))
            read = ast.Subscript(obj, index, ast.Load())
            target = ast.Subscript(obj, index, ast.Store())
        result = ast.Call(ast.Name("_x5.idiv",ast.Load()),[read,node.value],[])
        assignments = prepare + [ast.Assign([target],result)]
        if prepare:
            assignments.append(ast.Delete([ast.Name(item.targets[0].id, ast.Del()) for item in prepare]))
        return [ast.fix_missing_locations(ast.copy_location(item,node)) for item in assignments]





class _FunctionName:
    def __init__(self, func):
        self.func = func

    @property
    def func_name(self):
        return self.func.__name__

    @func_name.setter
    def func_name(self, value):
        self.func.__name__ = value


class _BoundMethod(_FunctionName):
    @property
    def im_self(self):
        return self.func.__self__

    @property
    def im_func(self):
        return self.func.__func__

    @property
    def im_class(self):
        obj = self.func.__self__
        return obj if isinstance(obj, type) else type(obj)


class _UnboundMethod(_FunctionName):
    def __init__(self, func, owner):
        super().__init__(func)
        self.im_func = func
        self.im_class = owner
        self.im_self = None


def _method_attribute(lookup, owner, name, *default):
    value = lookup(owner, name, *default)
    if lookup is builtins.getattr and isinstance(owner, type) and isinstance(value, types.FunctionType):
        for cls in owner.__mro__:
            if name in vars(cls):
                if vars(cls)[name] is value:
                    return _UnboundMethod(value, owner)
                break
    return _function_attributes(value)


def _function_attributes(receiver):
    if isinstance(receiver, types.FunctionType):
        return _FunctionName(receiver)
    if isinstance(receiver, types.MethodType):
        return _BoundMethod(receiver)
    return receiver


_FUNCTION_ATTRIBUTES = ('func_name', 'im_func', 'im_self', 'im_class')


def _iterator_next(receiver):


    if type(receiver).__module__ in ('builtins', 'itertools') and hasattr(type(receiver), '__next__'):
        return receiver.__next__
    return receiver.next


class _LegacyAttributes(ast.NodeTransformer):
    def visit_Call(self, node):
        self.generic_visit(node)



        if (isinstance(node.func, ast.Name) and node.func.id == 'type'
                and len(node.args) == 3 and not node.keywords):
            helper = ast.Name('_x5.class.slots', ast.Load())
            return ast.copy_location(ast.Call(helper, [node.func, node], []), node)
        return node

    def visit_Attribute(self, node):
        self.generic_visit(node)
        if node.attr in _FUNCTION_ATTRIBUTES:
            field = node.value
            if node.attr != 'func_name' and isinstance(node.ctx, ast.Load):
                if isinstance(field, ast.Attribute):
                    helper = ast.Name('_x5.method.attribute', ast.Load())
                    get = ast.Name('_x5.getattr', ast.Load())
                    node.value = ast.copy_location(ast.Call(helper, [get, field.value, ast.Constant(field.attr)], []), field)
                    return node
                if (isinstance(field, ast.Call) and isinstance(field.func, ast.Name)
                        and field.func.id == 'getattr' and len(field.args) in (2, 3)
                        and not field.keywords and not any(isinstance(v, ast.Starred) for v in field.args)):
                    helper = ast.Name('_x5.method.attribute', ast.Load())
                    node.value = ast.copy_location(ast.Call(helper, [field.func, *field.args], []), field)
                    return node
            helper = ast.Name('_x5.function.attributes', ast.Load())
            node.value = ast.copy_location(ast.Call(helper, [node.value], []), node.value)
        elif node.attr == 'next' and isinstance(node.ctx, ast.Load):
            helper = ast.Name('_x5.iterator.next', ast.Load())
            return ast.copy_location(ast.Call(helper, [node.value], []), node)
        elif (node.attr == 'has_key' or node.attr in _DICT_LISTS or node.attr in _DICT_ITERATORS) and isinstance(node.ctx, ast.Load):
            name = ast.copy_location(ast.Name('_x5.dict.attribute', ast.Load()), node)
            return ast.copy_location(ast.Call(name, [node.value, ast.Constant(node.attr)], []), node)
        return node




_asset_encoding = 'ascii'


def _set_asset_encoding(name):
    global _asset_encoding
    codec = codecs.lookup(name)
    if not codec._is_text_encoding:
        raise LookupError('not a text encoding: ' + name)
    _asset_encoding = codec.name


class _NarrowText(str):


    def __new__(cls, raw):
        return str.__new__(cls, bytes(raw).decode("latin_1"))
    def decode(self, encoding=None, errors="strict"):
        codec = _asset_encoding if encoding is None else encoding
        return _Unicode(str.encode(self, "latin_1").decode(codec, errors))
    def __getitem__(self, key):
        return type(self)(str.__getitem__(self, key).encode("latin_1"))
    def __add__(self, other):
        if type(other) is _Unicode:
            return _Unicode(str.__add__(self.decode(), other))
        if type(other) in (_NarrowText, bytes, str):
            return _NarrowText(_string_bytes(self) + _string_bytes(other))
        return str.__add__(self, other) if isinstance(other, str) else NotImplemented
    def __radd__(self, other):
        if type(other) in (str, bytes):
            return _NarrowText(_string_bytes(other) + _string_bytes(self))
        return NotImplemented
    @staticmethod
    def _prefix(value):
        if isinstance(value, bytes):
            return value.decode('latin_1')
        if isinstance(value, tuple):
            return tuple(v.decode('latin_1') if isinstance(v, bytes) else v for v in value)
        return value
    def startswith(self, prefix, *bounds):
        return str.startswith(self, self._prefix(prefix), *bounds)
    def endswith(self, suffix, *bounds):
        return str.endswith(self, self._prefix(suffix), *bounds)
    def splitlines(self, keepends=False):
        return [type(self)(line) for line in str.encode(self, 'latin_1').splitlines(keepends)]
    def split(self, sep=None, maxsplit=-1):


        if type(sep) is str or isinstance(sep, _NarrowText):
            try:
                sep = str.encode(sep, "latin_1")
            except UnicodeEncodeError:
                return self.decode(_asset_encoding).split(sep, maxsplit)
        elif isinstance(sep, str):
            return self.decode(_asset_encoding).split(sep, maxsplit)
        return [type(self)(part) for part in str.encode(self, "latin_1").split(sep, maxsplit)]
    def strip(self, chars=None):
        return type(self)(str.strip(self, chars).encode("latin_1"))




class _Unicode(str):
    def __new__(cls, value='', encoding=None, errors='strict'):



        if type(value) is str and encoding is not None:
            value = value.encode('utf-8')
        if isinstance(value, (bytes, _NarrowText)):
            value = value.decode(_asset_encoding if encoding is None else encoding, errors)
        elif encoding is not None:
            raise TypeError('unicode() encoding requires bytes')
        return str.__new__(cls, value)

    def __add__(self, other):
        if type(other) in (_NarrowText, bytes):
            return _Unicode(str.__add__(self, other.decode(_asset_encoding)))
        return str.__add__(self, other)


def _string_bytes(value):


    if isinstance(value, bytes):
        return value
    return str.encode(value, 'latin_1' if isinstance(value, _NarrowText) else 'utf-8')


def _legacy_unichr(value):
    return _Unicode(chr(value))


class _AbsentWinError:


    def __get__(self, instance, owner):
        raise AttributeError("winerror")


class _WindowsError(OSError):

    winerror = _AbsentWinError()




_ORDERED = {'Lt': operator.lt, 'LtE': operator.le, 'Gt': operator.gt, 'GtE': operator.ge}
_CHAIN_OPS = {**_ORDERED, 'Eq': operator.eq, 'NotEq': operator.ne, 'Is': operator.is_,
              'IsNot': operator.is_not, 'In': lambda left, right: left in right,
              'NotIn': lambda left, right: left not in right}





_ORDER_TYPE = {type(None): 'NoneType', bool: '', int: '', float: '',
               str: 'unicode', _Unicode: 'unicode', bytes: 'str', _NarrowText: 'str',
               tuple: 'tuple', list: 'list', types.MethodType: 'instancemethod',
               types.BuiltinMethodType: 'builtin_function_or_method'}




_classic_classes = weakref.WeakSet()
_asset_classes = weakref.WeakSet()
_native_build_class = builtins.__build_class__

def _asset_truth(value, fallback=False):

    for base in type.__getattribute__(type(value), '__mro__'):
        namespace = type.__getattribute__(base, '__dict__')
        if '__nonzero__' in namespace:
            hook = namespace['__nonzero__']
            if hasattr(type(hook), '__get__'):
                hook = type(hook).__get__(hook, value, type(value))
            answer = hook()
            if not isinstance(answer, int):
                raise TypeError("__nonzero__ should return bool or int")
            return int.__index__(answer) != 0
    return fallback


def _asset_slots(factory, cls):
    if (factory is type and isinstance(cls, type)
            and '__nonzero__' in type.__getattribute__(cls, '__dict__')):
        cls.__bool__ = _asset_truth
    return cls


def _asset_class(body, name, /, *bases, **keywords):
    cls = _native_build_class(body, name, *bases, **keywords)
    if type(cls) is type and cls.__qualname__ == name:
        _asset_classes.add(cls)
    if (type(cls) is type and not keywords and '__metaclass__' not in vars(cls)
            and '__metaclass__' not in body.__globals__
            and all(type(base) is type and base in _classic_classes for base in bases)):
        _classic_classes.add(cls)
    elif (type(cls) is type and '__eq__' in vars(cls) and '__hash__' in vars(cls)
          and cls.__hash__ is None and '__hash__' not in body.__code__.co_names):




        del cls.__hash__
    return _asset_slots(type, cls)


def _classic_hook(obj, name):


    if name in vars(obj):
        return vars(obj)[name]
    if any(name in vars(cls) for cls in type(obj).__mro__[:-1]):
        return getattr(obj, name)
    missing = getattr(type(obj), '__getattr__', None)
    if missing is not None:
        try:
            return missing(obj, name)
        except AttributeError:
            pass
    return NotImplemented


_classic_ops = {'Lt': ('__lt__', '__gt__'), 'LtE': ('__le__', '__ge__'),
                'Gt': ('__gt__', '__lt__'), 'GtE': ('__ge__', '__le__'),
                'Eq': ('__eq__', '__eq__')}

def _classic_order(left, right, name):
    first, second = _classic_ops[name]
    for obj, other, method in ((left, right, first), (right, left, second)):
        fn = _classic_hook(obj, method)
        if fn is not NotImplemented:
            result = fn(other)
            if result is not NotImplemented:
                return result


    for obj in (left, right):
        if _classic_hook(obj, '__coerce__') is not NotImplemented:
            raise NotImplementedError('Python 2 classic comparison coercion requires its numeric protocol')
    for obj, other, direction in ((left, right, 1), (right, left, -1)):
        fn = _classic_hook(obj, '__cmp__')
        if fn is not NotImplemented:
            result = fn(other)
            if result is not NotImplemented:
                rank = operator.index(result)
                return _CHAIN_OPS[name](direction * rank, 0)


    return _CHAIN_OPS[name](id(left), id(right))


def _classic_pair(left, right):
    a, b = type(left), type(right)
    return type(a) is type and type(b) is type and a in _classic_classes and b in _classic_classes


_comparison_hooks = frozenset(('__lt__', '__le__', '__gt__', '__ge__', '__eq__',
                               '__ne__', '__cmp__', '__coerce__'))


def _identity_comparison(cls):




    return all(_comparison_hooks.isdisjoint(type.__getattribute__(base, '__dict__'))
               for base in type.__getattribute__(cls, '__mro__') if base is not object)


def _member_equal(left, right):
    if left is right:
        return True
    if _classic_pair(left, right):
        return _classic_order(left, right, 'Eq')
    if type(left) is type(right) and type(left) in (tuple, list):


        if type(left) is list and len(left) != len(right):
            return False
        return all(_member_equal(a,b) for a,b in zip(left,right)) and len(left) == len(right)
    return left == right


def _legacy_order(left, right, name):
    operation = _ORDERED[name]
    lt, rt = type(left), type(right)
    if lt is rt and (lt is int or lt is str or lt is float):
        return operation(left, right)
    if lt is rt and (lt is list or lt is tuple):
        for a, b in zip(left, right):
            if not _member_equal(a, b):
                return _legacy_order(a, b, name)
        return operation(len(left), len(right))
    if _classic_pair(left, right):
        return _classic_order(left, right, name)
    if lt is rt and _identity_comparison(lt):
        return operation(id(left), id(right))


    if ((type(lt) is not type and lt is not _Unicode) or (type(rt) is not type and rt is not _Unicode)
            or lt not in _ORDER_TYPE or rt not in _ORDER_TYPE):
        return operation(left, right)
    if left is None or right is None:
        return operation(left is not None, right is not None)
    ln, rn = _ORDER_TYPE[lt], _ORDER_TYPE[rt]
    if ln == rn == 'str' and lt is not rt:
        if lt is _NarrowText:
            left = str.encode(left, 'latin_1')
        if rt is _NarrowText:
            right = str.encode(right, 'latin_1')
    elif {ln, rn} == {'unicode', 'str'}:
        if ln == 'str':
            left = left.decode(_asset_encoding)
        else:
            right = right.decode(_asset_encoding)
        return operation(left, right)
    if ln != rn:
        return operation(ln, rn)
    return operation(left, right)


def _cmp_result(value):


    try:
        if not isinstance(value, int):
            if type(value) in _classic_classes:
                convert = _classic_hook(value, '__int__')
                if convert is NotImplemented:
                    raise TypeError('an integer is required')
                value = convert()
            else:
                convert = next((vars(cls)['__int__'] for cls in type(value).__mro__
                                if '__int__' in vars(cls)), None)
                if convert is None:
                    raise TypeError('an integer is required')
                if hasattr(type(convert), '__get__'):
                    convert = type(convert).__get__(convert, value, type(value))
                value = convert()
        if not isinstance(value, int):
            raise TypeError('nb_int should return int object')
        value = int.__int__(value)
        if not -(1 << 31) <= value < (1 << 31):
            raise OverflowError('C long overflow')
    except BaseException:
        raise TypeError('comparison did not return an int') from None
    return -1 if value < 0 else 1 if value > 0 else 0


def _classic_three_way(left, right):
    for obj in (left, right):
        if _classic_hook(obj, '__coerce__') is not NotImplemented:
            raise NotImplementedError('Python 2 classic comparison coercion requires its numeric protocol')
    for obj, other, direction in ((left, right, 1), (right, left, -1)):
        method = _classic_hook(obj, '__cmp__')
        if method is not NotImplemented:
            result = method(other)
            if result is not NotImplemented:
                return direction * _cmp_result(result)
    return NotImplemented


def _legacy_cmp(left, right, /):


    if left is right:
        return 0
    if _classic_pair(left, right):
        direct = _classic_three_way(left, right)
        if direct is not NotImplemented:
            return direct
        for name, result in (('Eq', 0), ('Lt', -1), ('Gt', 1)):
            first, second = _classic_ops[name]



            for obj, other, method in ((left, right, first), (right, left, second),
                                       (right, left, second), (left, right, first)):
                callback = _classic_hook(obj, method)
                if callback is not NotImplemented:
                    compared = callback(other)
                    if compared is not NotImplemented:
                        if compared:
                            return result
                        break

        direct = _classic_three_way(left, right)
        if direct is not NotImplemented:
            return direct
        return -1 if id(left) < id(right) else 1
    lt, rt = type(left), type(right)
    if lt is rt and _identity_comparison(lt):
        return -1 if id(left) < id(right) else 1
    if lt not in _ORDER_TYPE or rt not in _ORDER_TYPE:
        raise NotImplementedError('Python 2 cmp requires the original custom type comparison protocol')
    if _member_equal(left, right):
        return 0
    if _legacy_order(left, right, 'Lt'):
        return -1
    if _legacy_order(left, right, 'Gt'):
        return 1


    if _ORDER_TYPE[lt] in ('str', 'unicode') and _ORDER_TYPE[rt] in ('str', 'unicode'):
        return 0
    if lt is rt and lt in (tuple, list):
        return -1 if id(left) < id(right) else 1
    raise NotImplementedError('Python 2 cmp unresolved numeric or type comparison')


def _exception_index(value, key):


    if isinstance(value, BaseException):
        if '__getitem__' in vars(value):
            return vars(value)['__getitem__'](key)
        if any('__getitem__' in vars(cls) for cls in type(value).__mro__):
            return getattr(value, '__getitem__')(key)
        return value.args[key]
    return value[key]


class _ExceptionIndexes(ast.NodeTransformer):
    def visit_Subscript(self, node):
        self.generic_visit(node)
        direct_slice = (isinstance(node.slice, ast.Slice)
                        or isinstance(node.slice, ast.Tuple)
                        and any(isinstance(part, ast.Slice) for part in node.slice.elts))
        if isinstance(node.ctx, ast.Load) and not direct_slice:
            return ast.copy_location(ast.Call(ast.Name('_x5.index', ast.Load()),
                                             [node.value, node.slice], []), node)
        return node


class _SortOperand:
    __slots__ = ('value', 'compare')

    def __init__(self, value, compare):
        self.value, self.compare = value, compare

    def __lt__(self, right):
        if self.compare is None:
            return _legacy_order(self.value, right.value, 'Lt')
        result = self.compare(self.value, right.value)
        if not isinstance(result, int):
            raise TypeError('comparison function must return int')
        return int.__lt__(result, 0)


def _sort_list(method, cmp=None, key=None, reverse=False):
    def decorate(value):
        return _SortOperand(value if key is None else key(value), cmp)
    return method(key=decorate, reverse=reverse)


def _legacy_sort(method, /, *args, **kwargs):



    if (type(method) is types.BuiltinMethodType and method.__name__ == 'sort'
            and isinstance(method.__self__, list)):
        return _sort_list(method, *args, **kwargs)
    return method(*args, **kwargs)


class _SortCalls(ast.NodeTransformer):
    def visit_Call(self, node):
        self.generic_visit(node)
        if isinstance(node.func, ast.Attribute) and node.func.attr == 'sort':
            method = node.func
            node.func = ast.copy_location(ast.Name('_x5.sort', ast.Load()), method)
            node.args.insert(0, method)
        return node


class _ComparisonOperand:


    __slots__ = ('value', 'operation')

    def __init__(self, value, operation):
        self.value, self.operation = value, operation

    def __lt__(self, right):
        if self.operation in _ORDERED:
            return _legacy_order(self.value, right.value, self.operation)
        return _CHAIN_OPS[self.operation](self.value, right.value)


class _OrderedComparisons(ast.NodeTransformer):
    def visit_Compare(self, node):
        self.generic_visit(node)
        operations = [type(op).__name__ for op in node.ops]
        if not any(name in _ORDERED for name in operations):
            return node

        def wrap(origin, function, args):
            call = ast.Call(ast.Name(function, ast.Load()), args, [])
            return ast.copy_location(call, origin)

        if len(operations) == 1:
            return wrap(node, '_x5.order', [node.left, node.comparators[0], ast.Constant(operations[0])])


        values = [wrap(value, '_x5.comparison.operand', [value, ast.Constant(operation)])
                  for value, operation in zip([node.left, *node.comparators], [*operations, None])]
        return ast.copy_location(ast.Compare(values[0], [ast.Lt() for _ in operations], values[1:]), node)


class _AssetTextFile:
    def __init__(self, stream, mode):
        self._stream = stream
        self.mode = mode

    def __getattr__(self, name):
        return getattr(self._stream, name)

    def __enter__(self):
        self._stream.__enter__()
        return self

    def __exit__(self, *exc):
        return self._stream.__exit__(*exc)


class _AssetTextInput(_AssetTextFile):


    _eof = False

    def seek(self, offset, whence=0):
        self._stream.seek(offset, whence)
        self._eof = False

    def _read(self, size, line):
        if self._stream.closed:
            raise ValueError('I/O operation on closed file')
        read = self._stream.readline if line else self._stream.read
        out = bytearray()
        while not self._eof and (size < 0 or len(out) < size):
            part = read(-1 if size < 0 else size - len(out))
            if not part:
                break
            if b'\x1a' in part:
                part = part.partition(b'\x1a')[0]
                self._eof = True
            elif part.endswith(b'\r'):

                following = self._stream.read(1)
                if following == b'\n':
                    part += following
                elif following:
                    self._stream.seek(-1, 1)
            out.extend(part.replace(b'\r\n', b'\n'))
            if size < 0 or (line and part.endswith(b'\n')):
                break
        return _NarrowText(out)

    def read(self, size=-1):
        return self._read(size, False)

    def readline(self, size=-1):
        return self._read(size, True)

    def readlines(self, sizehint=-1):
        result, size = [], 0
        for line in self:
            result.append(line)
            size += len(line)
            if 0 < sizehint <= size:
                break
        return result

    def __iter__(self):
        return self

    def __next__(self):
        line = self.readline()
        if not line:
            raise StopIteration
        return line

    next = __next__


def _file_bytes(value):

    if isinstance(value, _NarrowText):
        value = str.encode(value, 'latin_1')
    elif isinstance(value, str):
        value = str.encode(value, _asset_encoding)
    if not isinstance(value, bytes):
        raise TypeError('expected string or bytes')
    return value


class _AssetBinaryOutput(_AssetTextFile):
    def write(self, value):
        if not isinstance(value, (str, bytes)):
            return self._stream.write(value)
        self._stream.write(_file_bytes(value))

    def writelines(self, lines):
        for line in lines:
            self.write(line)


class _AssetTextOutput(_AssetTextFile):


    def __init__(self, stream, mode, line_buffered):
        super().__init__(stream, mode)
        self._line_buffered = line_buffered

    def write(self, value):
        value = _file_bytes(value)
        self._stream.write(value.replace(b'\n', b'\r\n'))
        if self._line_buffered and b'\n' in value:
            self._stream.flush()

    def writelines(self, lines):
        for line in lines:
            self.write(line)


def _asset_filename(name):


    if isinstance(name, str) and '\\' in name:
        return str.replace(name, '\\', '/')
    if isinstance(name, bytes) and b'\\' in name:
        return bytes.replace(name, b'\\', b'/')
    return name


def _asset_open(name, mode='r', buffering=-1, *args, **kwargs):
    name = _asset_filename(name)
    opener, reader = _native_open, _AssetTextInput
    active = globals().get('_scenario_input')
    if active is not None and active.matches(name):
        opener, reader = active.open, _ScenarioTextInput
    if mode in ('r', 'rt') and not args and not kwargs:
        stream = opener(name, 'rb', -1 if buffering == 1 else buffering)
        return reader(stream, mode)
    if mode in ('w', 'wt', 'a', 'at') and not args and not kwargs:
        stream = opener(name, mode[0] + 'b', -1 if buffering == 1 else buffering)
        return _AssetTextOutput(stream, mode, buffering == 1)
    stream = opener(name, mode, buffering, *args, **kwargs)
    if mode in ('wb', 'ab'):
        return _AssetBinaryOutput(stream, mode)
    return stream


def _decode_method(value):



    if type(value) in (str, _Unicode):
        def decode(encoding=None, errors='strict'):
            raw = str.encode(value, 'utf-8' if type(value) is str else _asset_encoding)
            return _Unicode(raw, encoding, errors)
        return decode
    return value.decode


def _encode_method(value):


    method = value.encode
    if type(value) not in (str, _Unicode, _NarrowText):
        return method
    def encode(encoding=None, errors='strict'):
        encoding = _asset_encoding if encoding is None else encoding
        if type(value) is _NarrowText:


            raw = method('latin_1')
            return _NarrowText(raw.decode(_asset_encoding).encode(encoding, errors))
        return _NarrowText(method(encoding, errors))
    return encode


def _join_method(value):


    method = value.join
    if type(value) not in (str, _NarrowText, _Unicode):
        return method

    def join(sequence, /):
        parts = sequence if type(sequence) in (list, tuple) else list(sequence)
        if type(value) is str and all(type(s) is str for s in parts):
            return method(parts)
        if type(value) is _Unicode or any(isinstance(s, _Unicode) for s in parts):
            def wide(s):
                if isinstance(s, (bytes, _NarrowText)):
                    return s.decode(_asset_encoding)
                return s
            return _Unicode(str.join(wide(value), map(wide, parts)))
        return _NarrowText(_string_bytes(value).join(map(_string_bytes, parts)))
    return join


class _StringMethods(ast.NodeTransformer):
    def __init__(self, bindings):
        self.bindings = bindings

    def visit_Attribute(self, node):
        self.generic_visit(node)
        if node.attr in ('decode', 'encode', 'join') and isinstance(node.ctx, ast.Load):
            name = '_x5.' + node.attr
            self.bindings.append(name)
            return ast.copy_location(ast.Call(ast.Name(name, ast.Load()), [node.value], []), node)
        return node


def _percent_text(value, conversion, wide):
    if conversion == 'r':
        if type(value) in (bytes, _NarrowText):
            raw = value if isinstance(value, bytes) else str.encode(value, 'latin_1')
            return repr(raw)[1:]
        if type(value) in (str, _Unicode):
            return 'u' + ascii(value)
        return repr(value)
    if isinstance(value, (bytes, _NarrowText)):
        return value.decode(_asset_encoding if wide else 'latin_1')
    if isinstance(value, str):
        return str(value)

    method = getattr(value, '__unicode__', None) if wide else None
    result = method() if method is not None else str(value)
    if not isinstance(result, (str, bytes)):
        raise TypeError('__unicode__ returned non-string')
    if isinstance(result, (bytes, _NarrowText)):
        return result.decode(_asset_encoding if wide else 'latin_1')
    return result if method is not None else str.encode(result, _asset_encoding).decode(_asset_encoding)


def _percent_fields(fmt, original, wide):



    args = original
    arglen = tuple.__len__(args) if isinstance(args, tuple) else -1
    index = 0 if arglen >= 0 else -2
    mapping = (original if not isinstance(original, (tuple, str, bytes))
               and any('__getitem__' in vars(cls) for cls in type(original).__mro__) else None)

    def take():
        nonlocal index
        if index >= arglen:
            raise TypeError('not enough arguments for format string')
        index += 1
        return args if arglen < 0 else tuple.__getitem__(args, index - 1)

    parts, position = [], 0
    while position < len(fmt):
        start = fmt.find('%', position)
        if start < 0:
            parts.append(fmt[position:])
            break
        parts.append(fmt[position:start])
        saved_index = index
        end = start + 1
        if end < len(fmt) and fmt[end] == '(':
            if mapping is None:
                raise TypeError('format requires a mapping')
            key_start, depth = end + 1, 1
            while depth and end + 1 < len(fmt):
                end += 1
                depth += (fmt[end] == '(') - (fmt[end] == ')')
            if depth:
                raise ValueError('incomplete format key')
            key = fmt[key_start:end]
            args = mapping[_Unicode(key) if wide else _NarrowText(key.encode('latin_1'))]
            arglen, index = -1, -2
            end += 1
        spec_start = end
        while end < len(fmt) and fmt[end] in '-+ #0':
            end += 1
        fields = []


        for precision in (False, True):
            if precision:
                if end >= len(fmt) or fmt[end] != '.':
                    break
                end += 1
            if end < len(fmt) and fmt[end] == '*':
                star = take()
                if not isinstance(star, int):
                    raise TypeError('* wants int')
                fields.append(max(star, 0) if precision else star)
                end += 1
            else:
                while end < len(fmt) and '0' <= fmt[end] <= '9':
                    end += 1
            if not precision:
                width_end, width_fields = end, len(fields)
        if end < len(fmt) and fmt[end] in 'hlL':
            end += 1
        if end >= len(fmt):
            raise ValueError('incomplete format')
        conversion = fmt[end]
        spec = '%' + fmt[spec_start:end + 1]
        value = take() if conversion != '%' else '%'
        if conversion not in 'srdiuoxXeEfFgGc%':
            raise ValueError('unsupported format character %r at index %d' % (conversion, end))
        if not wide and conversion in 'sc' and isinstance(value, str) and not isinstance(value, _NarrowText):


            remaining = tuple.__getitem__(original, slice(saved_index, None)) if isinstance(original, tuple) and saved_index > 0 else original
            suffix = _percent_fields(fmt[start:].encode('latin_1').decode(_asset_encoding), remaining, True)
            return _Unicode(''.join(parts).encode('latin_1').decode(_asset_encoding) + suffix)
        if conversion in 'sr':
            value = _percent_text(value, conversion, wide)
            spec = spec[:-1] + 's'
        elif conversion == 'c':
            if isinstance(value, (bytes, _NarrowText)):
                value = value.decode(_asset_encoding if wide else 'latin_1')
            elif not wide and isinstance(value, int) and not 0 <= value <= 255:
                raise OverflowError('%c arg not in range(256)')
        elif conversion == '%':

            spec = '%' + fmt[spec_start:width_end] + 's'
            fields = fields[:width_fields]
        parts.append(spec % tuple([*fields, value]))
        position = end + 1
    if index < arglen and mapping is None:
        raise TypeError('not all arguments converted during string formatting')
    result = ''.join(parts)
    return _Unicode(result) if wide else _NarrowText(result.encode('latin_1'))


def _literal_percent(original, args, literal):


    if isinstance(args, str) and type(args) not in (str, _Unicode, _NarrowText):
        return original % args
    wide = isinstance(literal, str)
    return _percent_fields(literal if wide else literal.decode('latin_1'), args, wide)


def _narrow_literal_bytes(token, encoding, errors='strict'):
    raw = token[:1] in ('r', 'R')
    if raw:
        token = token[1:]
    quotes = 3 if token.startswith(("'''", '"""')) else 1
    body = token[quotes:-quotes].encode(encoding, errors)
    return body if raw else codecs.escape_decode(body)[0]


class _LiteralFormats(ast.NodeTransformer):
    def __init__(self, source, encoding):


        self.lines = source.encode('utf-8').split(b'\n')
        self.encoding = 'utf-8' if encoding == 'utf-8-sig' else encoding

    def tokens(self, node):
        first, last = node.lineno - 1, node.end_lineno - 1
        if first == last:
            data = self.lines[first][node.col_offset:node.end_col_offset]
        else:
            data = b'\n'.join([self.lines[first][node.col_offset:],
                               *self.lines[first + 1:last], self.lines[last][:node.end_col_offset]])
        segment = data.decode('utf-8')
        return tokenize.generate_tokens(io.StringIO('(' + segment + '\n)').readline)

    def literal(self, node):


        parts = []
        for token in self.tokens(node):
            if token.type != tokenize.STRING:
                continue
            if re.match(r'(?i)r?[ub]', token.string):
                parts.append(ast.literal_eval(token.string))
            else:
                parts.append(_narrow_literal_bytes(token.string, self.encoding))
        if any(isinstance(part, str) for part in parts):
            return ''.join(part if isinstance(part, str) else part.decode(_asset_encoding) for part in parts)
        return b''.join(parts)

    def operand(self, node):


        if isinstance(node, ast.Constant) and isinstance(node.value, str):
            value = self.literal(node)
            result = ast.Constant(value)
            if isinstance(value, bytes):
                result = ast.Call(ast.Name('_x5.narrow', ast.Load()), [result], [])
            return ast.copy_location(result, node)
        if isinstance(node, ast.Tuple):
            node.elts = [self.operand(item) for item in node.elts]
        elif isinstance(node, ast.Dict):
            node.keys = [self.operand(item) if item is not None else None for item in node.keys]
            node.values = [self.operand(item) for item in node.values]
        return node

    def visit_BinOp(self, node):
        self.generic_visit(node)
        if isinstance(node.op, ast.Mod) and isinstance(node.left, ast.Constant) and isinstance(node.left.value, str):
            args = [node.left, self.operand(node.right), ast.Constant(self.literal(node.left))]
            return ast.copy_location(ast.Call(ast.Name('_x5.literal.percent', ast.Load()), args, []), node)
        return node



class _AssetLiterals(ast.NodeTransformer):
    def __init__(self, tree, source, encoding):
        literals = _LiteralFormats(source, encoding)


        docstrings = set()
        for owner in ast.walk(tree):
            if (isinstance(owner, (ast.Module, ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef))
                    and owner.body and isinstance(owner.body[0], ast.Expr)):
                docstrings.add(owner.body[0].value)
        self.values = {}
        for node in ast.walk(tree):
            if not isinstance(node, ast.Constant) or type(node.value) is not str or node in docstrings:
                continue
            if node.value.isascii() and not any(
                    token.type == tokenize.STRING and re.match(r"""[uU](?=['"])""", token.string)
                    for token in literals.tokens(node)):
                continue



            value = literals.literal(node)
            if isinstance(value, str) or value != node.value.encode('utf-8'):
                self.values[node] = value

    def visit_Constant(self, node):


        if node not in self.values:
            return node
        value = self.values[node]
        ctor = '_x5.unicode.literal' if isinstance(value, str) else '_x5.narrow'
        return ast.copy_location(ast.Call(ast.Name(ctor, ast.Load()), [ast.Constant(value)], []), node)


def _legacy_file(name, mode='r', buffering=-1):
    name = _asset_filename(name)
    opener = _asset_open if builtins.open is _native_open else builtins.open
    return opener(name, mode, buffering)


def _legacy_boolean_probe(source):



    if 'NameError' not in source or not re.search(r'(?m)^[ \t\f]*True[ \t\f]*,[ \t\f]*False[ \t\f]*=', source):
        return source
    pattern = ('try', ':', 'NEWLINE', 'INDENT', 'True', ',', 'False', 'NEWLINE',
               'DEDENT', 'except', 'NameError', ':', 'NEWLINE', 'INDENT',
               'True', ',', 'False', '=')
    initializers = (('1', ',', '0'), ('(', '0', '==', '0', ',', '0', '!=', '0', ')'))
    tokens = [t for t in tokenize.generate_tokens(io.StringIO(source).readline)
              if t.type not in (tokenize.COMMENT, tokenize.NL)]
    names = [tokenize.tok_name[t.type] if t.type in (tokenize.NEWLINE, tokenize.INDENT, tokenize.DEDENT)
             else t.string for t in tokens]
    lines = source.splitlines(keepends=True)
    for i, token in enumerate(tokens):
        if token.string != 'try' or tuple(names[i:i+len(pattern)]) != pattern:
            continue
        start = i + len(pattern)
        value = next((v for v in initializers
                      if tuple(names[start:start+len(v)+2]) == v + ('NEWLINE', 'DEDENT')), None)
        if value is None:
            continue
        first, last = tokens[start-4], tokens[start+len(value)-1]
        if first.start[0] == last.end[0]:
            n = first.start[0]-1
            lines[n] = lines[n][:first.start[1]] + 'pass' + lines[n][last.end[1]:]
    return ''.join(lines)


def _source_text(source):
    try:
        encoding, header = tokenize.detect_encoding(io.BytesIO(source).readline)
    except SyntaxError as error:


        if not isinstance(error.__context__, UnicodeDecodeError) or source.startswith(codecs.BOM_UTF8):
            raise
        reader = io.BytesIO(source)
        header = [reader.readline(), reader.readline()]
        if any(re.match(br'^[ \t\f]*#.*?coding[:=]', line) for line in header):
            raise
        encoding = 'utf-8'
    try:
        text = source.decode(encoding)
    except UnicodeDecodeError:


        if encoding != 'utf-8' or source.startswith(codecs.BOM_UTF8) or any(
                re.match(br'^[ \t\f]*#.*?coding[:=]', line) for line in header):
            raise
        text = source.decode('utf-8', 'surrogateescape').replace("\r\n", "\n").replace("\r", "\n")


        marker = next(chr(n) for n in range(0xe000, 0xf900) if chr(n) not in text)
        invalid = r'[\udc80-\udcff]'
        probe = normalize_indentation(re.sub(invalid, marker, text))
        lost = iter(re.findall(invalid, text))
        tokens = []
        for token in tokenize.generate_tokens(io.StringIO(probe).readline):
            if marker in token.string:
                original = re.sub(marker, lambda _: next(lost), token.string)
                if token.type == tokenize.COMMENT:
                    value = token.string.replace(marker, '\ufffd')
                elif token.type == tokenize.STRING and token.string.startswith(("'", '"', "r'", 'r"', "R'", 'R"')):



                    raw = _narrow_literal_bytes(original, 'utf-8', 'surrogateescape')
                    quoted = repr(raw)[1:]
                    value = quoted[:-1] + '\\\n' * original.count('\n') + quoted[-1]
                else:
                    raise
                token = token._replace(string=value)
            tokens.append(token)
        text = tokenize.untokenize(tokens)
    return encoding, text.replace("\r\n", "\n").replace("\r", "\n")


def _legacy_tokens(source):


    if '<>' not in source and not re.search(r'\\[uUN]', source):
        return source
    offsets = [0]
    for line in io.StringIO(source):
        offsets.append(offsets[-1] + len(line))
    def position(where):
        return offsets[where[0]-1] + where[1]

    previous = None
    parts, last = [], 0
    for token in tokenize.generate_tokens(io.StringIO(source).readline):


        if token.type == tokenize.OP and token.string == '<>':
            parts.extend((source[last:position(token.start)], '!='))
            last = position(token.end)
        elif (previous is not None and previous.type == token.type == tokenize.OP
              and previous.string == '<' and token.string == '>' and previous.end == token.start):
            parts.extend((source[last:position(previous.start)], '!='))
            last = position(token.end)
        elif token.type == tokenize.STRING and token.string[0] in ('"', "'"):
            escaped = re.sub(r'\\\\|\\(?=[uUN])', lambda m: '\\\\', token.string)
            if escaped != token.string:
                parts.extend((source[last:position(token.start)], escaped))
                last = position(token.end)
        previous = token
    parts.append(source[last:])
    return ''.join(parts)


def _translate(names, origin, source):

    bindings = []
    encoding, text = _source_text(source)
    normalized = _simple_statements(_legacy_tokens(normalize_indentation(text + "\n")))
    normalized, unpack = _tuple_parameters(normalized)
    if ',' in normalized and ('except' in normalized or 'raise' in normalized):
        normalized = _except_bindings(normalized, names)
        helpers = {}
        normalized = _raise_statements(normalized, names, helpers)
        bindings.extend(helpers)
    normalized = _legacy_boolean_probe(normalized)
    ordered = '<' in normalized or '>' in normalized
    sorting = 'sort' in normalized
    string_methods = any(k in normalized for k in ('decode', 'encode', 'join'))
    formatting = '%' in normalized
    literals = (bool(re.search(r"""\b[uU](?=['"])|\\(?:x[\da-fA-F]{2}|[0-7]{3})""", normalized))
                or (encoding not in ('utf-8', 'utf-8-sig') and not normalized.isascii()))
    attributes = any(name in normalized for name in
                     ('has_key', 'keys', 'values', 'items', 'next', 'type', *_FUNCTION_ATTRIBUTES))
    indexing = '[' in normalized
    if unpack or sorting or ordered or string_methods or formatting or attributes or literals or indexing or '/' in normalized:
        tree = ast.parse(normalized, origin)
        if unpack:
            _unpack_parameters(tree, unpack)
        constants = _AssetLiterals(tree, normalized, encoding) if literals else None
        if sorting:
            tree = _SortCalls().visit(tree)
            bindings.append('_x5.sort')
        if string_methods:
            tree = _StringMethods(bindings).visit(tree)
        if formatting:
            tree = _LiteralFormats(normalized, encoding).visit(tree)
            bindings.extend(('_x5.literal.percent', '_x5.narrow'))
        if ordered:
            tree = _OrderedComparisons().visit(tree)
            bindings.extend(('_x5.order', '_x5.comparison.operand'))
        if attributes:
            tree = _LegacyAttributes().visit(tree)
            bindings.extend(('_x5.class.slots', '_x5.iterator.next', '_x5.method.attribute', '_x5.getattr',
                             '_x5.function.attributes', '_x5.dict.attribute'))
        if indexing:
            tree = _ExceptionIndexes().visit(tree)
            bindings.append('_x5.index')
        future_division = any(isinstance(n, ast.ImportFrom) and n.module == "__future__"
                              and any(alias.name == "division" for alias in n.names) for n in tree.body)
        if '/' in normalized and not future_division:
            tree = _ClassicDivision().visit(tree)
            bindings.extend(("_x5.div", "_x5.idiv", "_x5.slice"))
        if constants is not None and constants.values:
            tree = constants.visit(tree)
            bindings.extend(('_x5.unicode.literal', '_x5.narrow'))
        normalized = ast.fix_missing_locations(tree)
    return compile(normalized, origin, "exec", dont_inherit=True), tuple(dict.fromkeys(bindings))


def _runtime_helper(name):
    if name.startswith('_x5_raise_value_'):
        return _raise_value
    return {
        '_x5.sort': _legacy_sort, '_x5.decode': _decode_method, '_x5.encode': _encode_method,
        '_x5.join': _join_method, '_x5.literal.percent': _literal_percent, '_x5.narrow': _NarrowText,
        '_x5.order': _legacy_order, '_x5.comparison.operand': _ComparisonOperand,
        '_x5.class.slots': _asset_slots, '_x5.iterator.next': _iterator_next,
        '_x5.function.attributes': _function_attributes,
        '_x5.method.attribute': _method_attribute, '_x5.getattr': builtins.getattr,
        '_x5.dict.attribute': _legacy_dict_attribute, '_x5.index': _exception_index,
        '_x5.div': _classic_div, '_x5.idiv': _inplace_div, '_x5.slice': slice,
        '_x5.unicode.literal': _Unicode,
    }[name]


class _ScriptCache:




    magic = b'x5script1'

    def __init__(self, directory, fingerprint):
        import hashlib, marshal
        self.digest, self.marshal = hashlib.sha256, marshal
        self.directory = directory
        self.seed = repr((fingerprint, importlib.util.MAGIC_NUMBER, sys.flags.optimize)).encode()

    def slot(self, names, origin, source):
        key = self.digest(self.seed)
        for part in (origin.encode('utf-8', 'surrogatepass'),
                     repr((sorted(names), sorted(vars(builtins)))).encode('utf-8', 'surrogatepass'), source):
            key.update(len(part).to_bytes(8, 'little'))
            key.update(part)
        stem = self.digest(origin.encode('utf-8', 'surrogatepass')).hexdigest()[:32]
        return self.directory + '/' + stem, key.digest()

    def load(self, path, key):
        try:
            with _native_open(path, 'rb') as stream:
                raw = stream.read()
        except OSError:
            return None
        start = len(self.magic)
        if (raw[:start] != self.magic or raw[start:start+32] != key
                or raw[start+32:start+64] != self.digest(raw[start+64:]).digest()):
            return None
        try:
            code, bindings = self.marshal.loads(raw[start+64:])
        except (EOFError, ValueError, TypeError):
            return None
        return code, bindings

    def store(self, path, key, value):
        import os
        temporary = path + '.' + str(os.getpid())
        try:
            body = self.marshal.dumps(value)
            os.makedirs(self.directory, 0o700, exist_ok=True)
            with _native_open(temporary, 'wb') as stream:
                stream.write(self.magic + key + self.digest(body).digest() + body)
            os.replace(temporary, path)
        except (OSError, ValueError):

            try:
                os.unlink(temporary)
            except OSError:
                pass


_script_cache = None


def bind_script_cache(directory, fingerprint):
    global _script_cache
    _script_cache = _ScriptCache(directory, fingerprint) if directory else None


def execute(module, origin, source):
    names = tuple(name for name in module.__dict__ if isinstance(name, str))
    cache, found = _script_cache, None
    if cache is not None:
        path, key = cache.slot(names, origin, source)
        found = cache.load(path, key)
    if found is None:
        found = _translate(names, origin, source)
        if cache is not None:
            cache.store(path, key, found)
    code, bindings = found
    module.__dict__.update((name, _runtime_helper(name)) for name in bindings)
    module.__dict__['__builtins__'] = dict(vars(builtins), __build_class__=_asset_class, basestring=(str,bytes), unicode=_Unicode, unichr=_legacy_unichr, WindowsError=_WindowsError, range=_legacy_range, map=_legacy_map, xrange=range, file=_legacy_file, cmp=_legacy_cmp,
                                           open=_asset_open if builtins.open is _native_open else builtins.open,
                                           __import__=_game_import)
    module.__file__ = origin
    exec(code, module.__dict__)


_game_modules = {}
_asset_extensions = {}


class Loader(importlib.abc.Loader):
    def __init__(self, origin, source):
        self.origin = origin
        self.source = source

    def exec_module(self, module):
        try:
            execute(module, self.origin, self.source)
            key = module.__name__.lower()
            extend = _asset_extensions.get(key)
            if extend is not None:
                extend(module)
            _game_modules[key] = module
        finally:
            self.source = None


class Finder(importlib.abc.MetaPathFinder):
    def __init__(self, read_source):
        self.read_source = read_source

    def find_spec(self, fullname, path=None, target=None):
        if path is not None or not fullname.isidentifier():
            return None
        resolved = self.read_source(fullname)
        if resolved is None:
            return None
        origin, source = resolved
        return importlib.util.spec_from_loader(fullname, Loader(origin, source), origin=origin)


def bind(read_source, documents=None):
    _bind_registry_documents(documents)
    sys.meta_path.insert(0, Finder(read_source))


def import_game(name):
    if not name.isidentifier():
        raise ImportError("expected a top-level game module: " + name)
    module = importlib.import_module(name)
    if not isinstance(module.__loader__, Loader):
        raise ImportError("module is outside the active game catalog: " + name)


def sdk_module(name, load, probe=False):


    stem = name.rsplit(".", 1)[0]
    if not stem.isidentifier():
        return None
    key = stem.lower()
    module = _game_modules.get(key)
    if module is not None and sys.modules.get(module.__name__) is module:
        return module
    if not load:
        return None
    try:
        import_game(stem)
    except ModuleNotFoundError as err:
        if probe or err.name == stem:
            return None
        raise
    except Exception:
        if probe:
            return None
        raise
    return _game_modules.get(key)


def bind_translation(extensions, service, object_text):
    class CyTranslator:
        def getText(self, key, args):
            if not isinstance(key, str) or not isinstance(args, tuple):
                raise TypeError("getText requires a narrow key and tuple")
            if "\x00" in key:
                raise ValueError("NUL in localization key")
            return _Unicode(service(key,args,False))

        def getObjectText(self, key, form, /):
            if key is None:
                key = b""
            if type(key) is _NarrowText:
                key = key.encode("latin_1")
            if type(key) not in (str, bytes) or not isinstance(form, int):
                raise TypeError("getObjectText requires a narrow key and an integer form")
            return _Unicode(object_text(key, isinstance(key, bytes), form))

        def changeTextColor(self, text, color):
            import operator
            if not isinstance(text, (str, bytes)):
                raise TypeError("changeTextColor requires a string")
            text = _Unicode(text)
            color = operator.index(color)
            if color == -1:
                return str(text)
            info = extensions.CyGlobalContext().getColorInfo(color)
            if info is None:
                raise IndexError("color outside active SDK ColorInfo")
            begin = service("[" + info.getType() + "]", (), True)
            end = service("[COLOR_REVERT]", (), True)
            return begin + text + end

        def getColorText(self, key, args, color):
            return self.changeTextColor(self.getText(key, args), color)

    CyTranslator.__module__ = extensions.__name__
    extensions.CyTranslator = CyTranslator

def bind_user_profile(extensions, snapshot):
    import json
    from types import MappingProxyType
    def field(value):
        if isinstance(value, list):
            return tuple(value)
        if isinstance(value, dict) and "narrow_bytes" in value:
            return _NarrowText(bytes.fromhex(value["narrow_bytes"]))
        return value
    values = MappingProxyType({name: field(value) for name, value in json.loads(snapshot).items()})
    def scalar(name):
        def read(self):
            value = self._values[name]
            if value is None:
                raise ValueError(name + ": unsupported PFL narrow text encoding")
            return value
        return read

    def indexed(name):
        def read(self, index):
            import operator
            index = operator.index(index)
            values = self._values[name]
            if not 0 <= index < len(values):
                raise IndexError(name + ": index outside active catalog")
            return values[index]
        return read

    if 'CyUserProfile' in extensions.__dict__:
        CyUserProfile = extensions.CyUserProfile
        if CyUserProfile is not globals().get('_profile_type'):
            raise RuntimeError("CyUserProfile was already installed by a different owner")
        for retired in CyUserProfile._values.keys() - values.keys():
            delattr(CyUserProfile, retired)
    else:
        class CyUserProfile:
            __slots__ = ()

    for name, value in values.items():
        setattr(CyUserProfile, name, (indexed if isinstance(value, tuple) else scalar)(name))
    CyUserProfile.__module__ = extensions.__name__
    CyUserProfile._values = values
    globals()['_profile_type'] = CyUserProfile
    extensions.CyUserProfile = CyUserProfile


def read_scalar(module_name, member, arguments):
    import json
    node = sys.modules[module_name]
    parts = member.split('.')
    for index, part in enumerate(parts):
        call = part.endswith('()')
        name = part[:-2] if call else part
        if not name.isidentifier():
            raise ValueError("invalid Python attribute: " + name)
        node = getattr(node, name)
        if call:
            node = node(*arguments) if index == len(parts)-1 else node()
        elif arguments and index == len(parts)-1:
            raise TypeError("arguments require a final method call")
    if node is not None and not isinstance(node, (bool, int, float, str)):
        raise TypeError("member does not resolve to a scalar")
    return json.dumps(node, allow_nan=False)

def bind_tabs(extensions, names, screen_names, invoke):
    if 'CyGTabCtrl' in extensions.__dict__:
        raise RuntimeError("CyGTabCtrl already has an owner")

    if 'CyDiplomacy' in extensions.__dict__:
        raise RuntimeError("CyDiplomacy already has an owner")

    def diplo_int(value):
        return value - (1 << 32) if value >= (1 << 31) else value

    def trade_offer(side, index):
        key = (side, signed_int(index))
        if not invoke(0, 'diplo.offerPresent', key):
            return None

        row = extensions.TradeData()
        row.ItemType = extensions.TradeableItems(diplo_int(invoke(0, 'diplo.offerItem', key)))
        row.iData = diplo_int(invoke(0, 'diplo.offerData', key))
        row.bOffering = bool(invoke(0, 'diplo.offerOffering', key))
        row.bHidden = bool(invoke(0, 'diplo.offerHidden', key))
        return row

    class CyDiplomacy:
        __slots__ = ()
        def getWhoTradingWith(self):
            return invoke(0, 'diplo.who', ())
        def clearUserComments(self):
            invoke(0, 'diplo.clear', ())
            if invoke(0, 'diplo.refreshing', ()):
                self.setAIComment(invoke(0, 'diplo.current', ()))
        def setAIString(self, key, args):
            invoke(0, 'diplo.ai', (extensions.CyTranslator().getText(key, args),))
        def setAIComment(self, comment):
            gc = extensions.CyGlobalContext()
            partner = gc.getPlayer(self.getWhoTradingWith())
            leader = gc.getLeaderHeadInfo(partner.getLeaderType())
            attitude = partner.AI_getAttitude(gc.getGame().getActivePlayer())
            mood = gc.getAttitudeInfo(attitude).getDescription()
            faith = partner.getStateReligion()
            religion = gc.getReligionInfo(faith).getButton() if faith >= 0 else ''
            civics = [partner.getCivics(i) for i in range(gc.getNumCivicOptionInfos())]
            icons = tuple(gc.getCivicInfo(i).getButton() for i in civics if i >= 0)
            invoke(0, 'diplo.participant', (gc.getPlayer(gc.getGame().getActivePlayer()).getName(),))
            invoke(0, 'diplo.comment', (int(comment), partner.getName(),
                                      partner.getCivilizationDescription(0), leader.getButton(),
                                      mood, religion) + icons)
        def addUserComment(self, comment, first, second, key, args):
            kind = extensions.CyGlobalContext().getDiplomacyInfo(comment).getType()
            invoke(0, 'diplo.reply', (int(comment), int(first), int(second), extensions.CyTranslator().getText(key, args), kind))
        def performHeadAction(self, action):
            invoke(0, 'diplo.action', (int(action),))
        def diploEvent(self, event, a, b):
            invoke(0, 'diplo.event', (int(event), int(a), int(b)))
        def getData(self):
            return diplo_int(invoke(0, 'diplo.data', ()))
        def startTrade(self, comment, current):
            invoke(0, 'diplo.startTrade', (int(comment), int(current)))
        def showAllTrade(self, show):
            invoke(0, 'diplo.show', (int(show),))
        def ourOfferEmpty(self):
            return bool(invoke(0, 'diplo.oursEmpty', ()))
        def theirOfferEmpty(self):
            return bool(invoke(0, 'diplo.theirsEmpty', ()))
        def getPlayerTradeOffer(self, index):
            return trade_offer(0, index)
        def getTheirTradeOffer(self, index):
            return trade_offer(1, index)
        def theirVassalTribute(self):
            return bool(invoke(0, 'diplo.tribute', ()))
        def isAIOffer(self):
            return bool(invoke(0, 'diplo.aiOffer', ()))
        def setAIOffer(self, enabled):
            invoke(0, 'diplo.setAI', (int(enabled),))
        def offerDeal(self):
            return bool(invoke(0, 'diplo.offer', ()))
        def implementDeal(self):
            invoke(0, 'diplo.accept', ())
        def counterPropose(self):
            return bool(invoke(0, 'diplo.counter', ()))
        def endTrade(self):
            invoke(0, 'diplo.endTrade', ())
        def closeScreen(self):
            invoke(0, 'diplo.close', ())
        def declareWar(self):
            invoke(0, 'diplo.war', ())
        def atWar(self):
            return bool(invoke(0, 'diplo.atWar', ()))
        def hasAnnualDeal(self):
            return bool(invoke(0, 'diplo.annual', ()))

    CyDiplomacy.__module__ = extensions.__name__
    extensions.CyDiplomacy = CyDiplomacy

    def flag(value):
        if value is None:
            return False
        if not isinstance(value, int) or not -(1 << 31) <= int.__index__(value) < (1 << 31):
            raise TypeError("expected a Python 2 int, bool or None")
        return int.__index__(value) != 0

    def control_flag(value):
        numeric = flag(value)
        if value is None or type(value) in (bool, int):
            return numeric
        return _asset_truth(value, numeric)

    def signed_int(value):
        if not isinstance(value, int):
            raise TypeError("expected a signed integer")
        value = operator.index(value)
        if not -(1 << 31) <= value < (1 << 31):
            raise OverflowError("outside signed int")
        return value

    def section_text(value):
        if isinstance(value, bytes):
            value = bytes.decode(value, 'latin_1')
        if not isinstance(value, str):
            raise TypeError("expected a Section caption")
        return str.split(value, '\0', 1)[0]

    def narrow_name(value):
        if not isinstance(value, (str, bytes)) or type(value) is _Unicode:
            raise TypeError("expected a byte-valued Tab control name or policy")
        if isinstance(value, bytes):
            value = bytes.decode(value, 'latin_1')
        return str.split(value, '\0', 1)[0]

    def create_receiver(tab, title, first, second):
        if not isinstance(title, (str, bytes)):
            raise TypeError("createByName requires a title")
        if isinstance(title, bytes):
            title = bytes.decode(title, 'latin_1')
        args = (str.split(title, '\0', 1)[0], flag(first), flag(second))
        handle = invoke(tab._dialog, 'createByName', args)
        if handle != tab._dialog:
            if type(tab) is borrowed_tab:

                tab.__class__ = CyGTabCtrl
            tab._dialog = handle

    class CyGTabCtrl:
        __slots__ = ('_dialog',)

        def __init__(self, title, flag_a, flag_b):
            self._dialog = invoke(0, 'create', (title, flag_a, flag_b))

        def create(self, /):
            create_receiver(self, "Tab Control", True, True)

        def createByName(self, title, first, second, /):
            create_receiver(self, title, first, second)

        def getText(self, name, /):
            return _Unicode(invoke(self._dialog, 'getText', (name,)))

    def method(name):
        def call(self, *args):
            if name == 'setValue' and len(args) == 2:
                if type(args[1]) not in (bool, int, float):
                    raise TypeError("setValue requires a numeric value")
                args = (args[0], float(args[1]))
            if name == 'changeDropdownContents' and len(args) == 2 and type(args[1]) is not tuple:
                raise TypeError("changeDropdownContents requires the authored tuple")
            if name in ('setNumColumns', 'addSectionSeparator'):
                if len(args) != 1:
                    raise TypeError(name + " requires an integer")
                args = (signed_int(args[0]),)
            if name in ('addTabSection', 'addSectionLabel', 'addSectionButton', 'addSectionCheckbox', 'addSectionRadioButton', 'addSectionEditCtrl'):
                expected = {'addTabSection': 1, 'addSectionLabel': 2, 'addSectionButton': 5, 'addSectionCheckbox': 6, 'addSectionRadioButton': 6, 'addSectionEditCtrl': 5}[name]
                if len(args) != expected:
                    raise TypeError(name + " requires its positional arguments")
                caption = section_text(args[0])
                tail = (flag(args[-1]),) if name in ('addSectionCheckbox', 'addSectionRadioButton') else ()
                fields = args[:-1] if tail else args
                args = ((caption,) if name == 'addTabSection' else
                        (caption,) + tuple(narrow_name(v) for v in fields[1:-1]) + (signed_int(fields[-1]),) + tail)
            if name == 'setRadioValue':
                if len(args) != 2 or not isinstance(args[1], (int, float)):
                    raise TypeError("setRadioValue requires a control name and a number")

                args = (narrow_name(args[0]), float(args[1]))
            if name in ('attachSpinner', 'addSectionSpinner'):
                if len(args) != 11 or any(not isinstance(v, (int, float)) for v in args[5:9]):
                    raise TypeError(name + " requires its eleven positional arguments")
                prefix = (tuple(narrow_name(v) for v in args[:5]) if name == 'attachSpinner' else
                          (section_text(args[0]),) + tuple(narrow_name(v) for v in args[1:4]) + (signed_int(args[4]),))
                args = prefix + tuple(float(v) for v in args[5:9]) + tuple(signed_int(v) for v in args[9:])
            if name == 'attachTitledPanel':
                if len(args) != 3:
                    raise TypeError("attachTitledPanel requires parent, name and title")
                args = (narrow_name(args[0]), narrow_name(args[1]), section_text(args[2]))
            if name == 'addSectionSlider':
                if len(args) != 8:
                    raise TypeError("addSectionSlider requires eight positional arguments")
                if isinstance(args[0], bytes) and not bytes.isascii(args[0]):
                    raise TypeError("expected a wide slider description")
                args = ((section_text(args[0]),) + tuple(narrow_name(v) for v in args[1:4]) +
                        tuple(signed_int(v) for v in args[4:]))
            if name == 'addSectionDropdown':
                if len(args) != 7 or type(args[1]) is not tuple:
                    raise TypeError("addSectionDropdown requires a key, tuple of items, callback, page and selection")
                args = ((narrow_name(args[0]), tuple(section_text(row) for row in args[1])) +
                        tuple(narrow_name(v) for v in args[2:5]) + tuple(signed_int(v) for v in args[5:]))
            if name in ('getDropDownSelection', 'setDropDownSelection'):
                if len(args) != (2 if name == 'getDropDownSelection' else 3):
                    raise TypeError(name + " requires its positional arguments")
                args = (section_text(args[0]), narrow_name(args[1])) + tuple(signed_int(v) for v in args[2:])
            if name == 'setEditCtrlText':
                if len(args) != 3:
                    raise TypeError("setEditCtrlText requires three strings")
                args = tuple(section_text(v) for v in args)
            if name in ('getCheckBoxState', 'setCheckBoxState', 'getRadioButtonState', 'setRadioButtonState'):
                if len(args) != (2 if name.startswith('get') else 3):
                    raise TypeError(name + " requires its positional arguments")
                args = (section_text(args[0]), section_text(args[1])) + tuple(flag(v) for v in args[2:])
                result = invoke(self._dialog, name, args)
                return bool(result) if name.startswith('get') else None
            if name == 'setActiveTab':
                if len(args) != 1:
                    raise TypeError("setActiveTab requires a signed integer")
                args = (signed_int(args[0]),)
            if name in ('getActiveTab', 'toggle', 'isEnabled', 'isNone', 'getControlsExpanding') and args:
                raise TypeError(name + " takes no arguments")
            if name in ('enable','setEnabled','setControlsExpanding'):
                expected = 2 if name == 'setEnabled' else 1
                if len(args) != expected:
                    raise TypeError(name + " requires its positional arguments")
                args = args[:-1] + (control_flag(args[-1]),)
            if name in ('setHitTest', 'setActivation', 'setTabFocus', 'setKeyFocus'):
                expected = 3 if name in ('setTabFocus', 'setKeyFocus') else 2
                if len(args) != expected:
                    raise TypeError(name + " requires its positional arguments")
                args = tuple(narrow_name(value) for value in args)
            if name in ('getValue', 'getRadioValue', 'setFocus', 'attachExpandSpacer', 'attachFixedSpacer', 'setEnabled', 'setSliderWidth'):
                expected = 2 if name in ('attachFixedSpacer', 'setEnabled', 'setSliderWidth') else 1
                if len(args) != expected:
                    raise TypeError(name + " requires its positional arguments")
                key = narrow_name(args[0])
                rest = args[1:]
                if name in ('attachFixedSpacer', 'setSliderWidth'):
                    if not isinstance(args[1], int):
                        raise TypeError(name + " requires an integer extent")
                    extent = operator.index(args[1])
                    if not -(1 << 31) <= extent < (1 << 31):
                        raise OverflowError(name + " extent outside signed int")
                    rest = (extent,)
                args = (key,) + rest
                if name in ('getValue', 'getRadioValue'):
                    return invoke(self._dialog, name, args)
            result = invoke(self._dialog, name, args)
            if name in ('getActiveTab', 'getDropDownSelection'):
                return result
            if name in ('isNone', 'getControlsExpanding', 'isEnabled'):
                return bool(result)
        return call

    for name in names.split():
        if name not in ('create', 'createByName'):
            setattr(CyGTabCtrl, name, method(name))
    CyGTabCtrl.__module__ = extensions.__name__
    extensions.CyGTabCtrl = CyGTabCtrl
    borrowed_tab = bind_builder_tools(extensions, invoke)

    if 'CyGInterfaceScreen' in extensions.__dict__:
        raise RuntimeError("CyGInterfaceScreen already has an owner")
    class CyGInterfaceScreen:
        __slots__ = ('_screen',)
        def __init__(self, name, screen_id):
            self._screen = invoke(0, 'screen.screen', (name, screen_id))

    def pull_down_query(name,args):
        expected = 1 if name == 'getSelectedPullDownID' else 2
        if len(args) != expected:
            raise TypeError(name + ' requires positional arguments')
        key = '' if args[0] is None else args[0]
        if not isinstance(key,(str,bytes)) or type(key) is _Unicode:
            raise TypeError(name + ' requires a byte-valued control name')
        if expected == 1:
            return (key,)
        value = operator.index(args[1])
        if value < -(1 << 31) or value >= (1 << 31):
            raise OverflowError('index outside native signed int')
        return (key,value)

    def screen_name(key):
        if key is None:
            return ''
        if isinstance(key, bytes):
            return memoryview(key)
        if isinstance(key, _NarrowText):
            return memoryview(str.encode(key, 'latin_1'))
        if not isinstance(key, str) or _Unicode in type(key).__mro__:
            raise TypeError('expected a byte-valued Screen name')
        return key

    def screen_wide(value):
        if isinstance(value, bytes):
            value = bytes.decode(value, _asset_encoding)
        elif isinstance(value, _NarrowText):
            value = str.encode(value, 'latin_1').decode(_asset_encoding)
        if not isinstance(value, str):
            raise TypeError('expected wide Screen text')
        return str.split(value, '\0', 1)[0]

    def screen_justification(value):
        if not isinstance(value, int):
            raise TypeError('expected unsigned justification flags')
        flags = operator.index(value)
        if not -(1 << 31) <= flags < 1 << 32:
            raise OverflowError('outside unsigned int')
        return flags & 0xffffffff

    def screen_method(name):
        def call(self, *args):
            if name == 'playMovie' and len(args) == 6 and extensions.CyUserProfile().getGraphicOption(extensions.GraphicOptionTypes.GRAPHICOPTION_NO_MOVIES):
                return self.hideScreen()
            if name == 'setMinimapColor' and len(args) == 5 and args[3] == -1:
                args = args[:3] + (extensions.CyGlobalContext().getInfoTypeForString('COLOR_CLEAR'), 1.0)
            if name == 'setMinimapMap' and len(args) == 6:
                args = replay_map(args[0]) + args[1:]
            if name == 'addSpecificUnitGraphicGFC' and len(args) == 13:
                unit = args[1]
                if not isinstance(unit, extensions.CyUnit) or _missing_sdk_object(unit):
                    raise TypeError("addSpecificUnitGraphicGFC requires a live CyUnit")
                args = (args[0], unit.getOwner(), unit.getID()) + args[2:]
            if name == 'addEditBoxGFC':
                if len(args) != 9:
                    raise TypeError(name + ' requires nine positional arguments')
                args = (screen_name(args[0]), *(signed_int(v) for v in args[1:5]),
                        signed_int(_sdk_enum(args[5], extensions.WidgetTypes)), signed_int(args[6]), signed_int(args[7]),
                        signed_int(_sdk_enum(args[8], extensions.FontTypes)))
            if name in ('getEditBoxString', 'setEditBoxString'):
                if len(args) != (1 if name == 'getEditBoxString' else 2):
                    raise TypeError(name + ' received the wrong number of arguments')
                args = (screen_name(args[0]),) if len(args) == 1 else (screen_name(args[0]), screen_wide(args[1]))
            if name == 'setTableNumRows':
                if len(args) != 2:
                    raise TypeError(name + ' requires two positional arguments')
                args = (screen_name(args[0]), signed_int(args[1]))
            if name in ('setEditBoxMaxCharCount', 'setTableRowHeight'):
                if len(args) != 3:
                    raise TypeError(name + ' requires three positional arguments')
                args = (screen_name(args[0]), signed_int(args[1]), signed_int(args[2]))
            if name == 'changeDrawControl':
                if len(args) != 2:
                    raise TypeError(name + ' requires two positional arguments')
                args = tuple(screen_name(v) for v in args)
            if name == 'addSimpleTableControlGFC':
                if len(args) != 6:
                    raise TypeError(name + ' requires six positional arguments')
                args = (screen_name(args[0]),) + tuple(signed_int(v) for v in args[1:5]) + (signed_int(_sdk_enum(args[5], extensions.TableStyles)),)
            if name == 'addTableHeaderGFC':
                if len(args) != 6:
                    raise TypeError(name + ' requires six positional arguments')
                args = (screen_name(args[0]), screen_wide(args[1]), signed_int(args[2]), signed_int(_sdk_enum(args[3], extensions.WidgetTypes)), signed_int(args[4]), signed_int(args[5]))
            if name == 'addItemToTableGFC':
                if len(args) != 5:
                    raise TypeError(name + ' requires five positional arguments')
                args = (screen_name(args[0]), screen_wide(args[1]), signed_int(_sdk_enum(args[2], extensions.WidgetTypes)), signed_int(args[3]), signed_int(args[4]))
            if name == 'commitTableRow':
                if len(args) != 1:
                    raise TypeError(name + ' requires a Screen control name')
                args = (screen_name(args[0]),)
            if name == 'attachTableControlGFC':
                if len(args) != 8:
                    raise TypeError(name + ' requires eight positional arguments')
                args = (screen_name(args[0]), screen_name(args[1]), signed_int(args[2]),
                        flag(args[3]), flag(args[4]), signed_int(args[5]), signed_int(args[6]),
                        signed_int(_sdk_enum(args[7], extensions.TableStyles)))
            if name in ('moveForward', 'moveBackward'):
                if len(args) != 1:
                    raise TypeError(name + ' requires one Screen name')
                args = (screen_name(args[0]),)
            if name == 'enableGridlines':
                if len(args) != 3:
                    raise TypeError(name + ' requires three positional arguments')
                args = (screen_name(args[0]), flag(args[1]), flag(args[2]))
            if name == 'setGraphGrid':
                if len(args) != 5:
                    raise TypeError(name + ' requires five positional arguments')
                if any(isinstance(v, (str, bytes, bytearray)) for v in args[1:]):
                    raise TypeError('expected graph coordinate')
                args = (screen_name(args[0]),) + tuple(float(v) for v in args[1:])
            if name == 'attachSlider':
                if len(args) != 13:
                    raise TypeError(name + ' requires thirteen positional arguments')
                args = (screen_name(args[0]), screen_name(args[1]),
                        *(signed_int(v) for v in args[2:9]),
                        signed_int(_sdk_enum(args[9], extensions.WidgetTypes)),
                        signed_int(args[10]), signed_int(args[11]), flag(args[12]))
            if name == 'attachDropDownBoxGFC':
                if len(args) != 3:
                    raise TypeError(name + ' requires three positional arguments')
                args = (screen_name(args[0]), screen_name(args[1]), flag(args[2]))
            if name == 'attachButtonGFC':
                if len(args) != 6:
                    raise TypeError(name + ' requires six positional arguments')
                args = (screen_name(args[0]), screen_name(args[1]), screen_wide(args[2]),
                        signed_int(_sdk_enum(args[3], extensions.WidgetTypes)), signed_int(args[4]), signed_int(args[5]))
            if name == 'setHelpLabel':
                if len(args) != 9:
                    raise TypeError(name + ' requires nine positional arguments')
                if not isinstance(args[7], extensions.FontTypes):
                    raise TypeError(name + ' requires a FontTypes value')
                args = (screen_name(args[0]), screen_name(args[1]), screen_wide(args[2]),
                        screen_justification(args[3]), *args[4:7], int(args[7]), screen_wide(args[8]))
            if name == 'setToolTipAlignment':
                if len(args) != 2 or not isinstance(args[1], extensions.ToolTipAlignTypes):
                    raise TypeError(name + ' requires a name and a ToolTipAlignTypes value')
                args = (screen_name(args[0]), int(args[1]))
            if name == 'modifyLabel':
                if len(args) != 3:
                    raise TypeError(name + ' requires three positional arguments')
                args = (screen_name(args[0]), screen_wide(args[1]), screen_justification(args[2]))
            if name in ('setLabel', 'setLabelAt'):
                if len(args) != 11:
                    raise TypeError(name + ' requires eleven positional arguments')
                args = (*args[:3], screen_justification(args[3]), *args[4:])
            if name == 'setExitText':
                if len(args) != 6:
                    raise TypeError(name + ' requires six positional arguments')
                flags = screen_justification(args[1])
                if not all(isinstance(v, (int, float)) for v in args[2:5]):
                    raise TypeError('expected numeric position')
                args = (screen_wide(args[0]), flags, *(float(v) for v in args[2:5]),
                        signed_int(_sdk_enum(args[5], extensions.FontTypes)))
            if name == 'setTableTextKey':
                if len(args) != 10:
                    raise TypeError(name + ' requires ten positional arguments')
                args = (screen_name(args[0]), signed_int(args[1]), screen_wide(args[2]),
                        signed_int(args[3]), screen_wide(args[4]),
                        signed_int(_sdk_enum(args[5], extensions.WidgetTypes))) + tuple(signed_int(v) for v in args[6:])
            if name in ('addDrawControlAt', 'addMultiListControlGFCAt'):
                drawing = name == 'addDrawControlAt'
                if len(args) != (10 if drawing else 11):
                    raise TypeError(name + ' received the wrong number of arguments')
                if drawing:
                    value = screen_name(args[2])
                else:
                    value = screen_wide(args[2])
                args = (screen_name(args[0]), screen_name(args[1]), value) + tuple(signed_int(v) for v in args[3:])
            if name in ('getScreenGroup', 'isRequiredForcedRedraw', 'getCurrentTime') and args:
                raise TypeError(name + ' takes no arguments')
            leader_call = name in ('setLeaderheadAdvisor', 'setLeaderheadMood', 'performLeaderheadAction', 'leaderheadKeyInput')
            if leader_call or name in ('getCheckBoxState', 'getTableNumColumns', 'getTableNumRows', 'appendTableRow'):
                expected = 2 if leader_call else 1
                if len(args) != expected:
                    raise TypeError(name + ' requires %d positional arguments' % expected)
                key = screen_name(args[0])
                args = (key, signed_int(args[1])) if expected == 2 else (key,)
            if name in ('getPullDownType','getPullDownData','getSelectedPullDownID'):
                args = pull_down_query(name,args)
            result = invoke(self._screen, 'screen.' + name, args)
            if name in ('getTableText', 'getEditBoxString'):
                return _Unicode(result)
            if name in ('isRequiredForcedRedraw', 'getCheckBoxState', 'isRowSelected', 'isActive', 'isPersistent', 'isAlwaysShown', 'getRenderInterfaceOnly', 'spaceShipCanChangeType'):
                return bool(result)
            if name in ('getCurrentTime','getScreenGroup','getXResolution','getYResolution','centerX','centerY','getPythonFileID','appendTableRow','getTableNumColumns','getTableNumRows','getSelectedPullDownID','getPullDownType','getPullDownData'):
                return result
        return call
    for name in screen_names.split():
        if name != 'screen':
            setattr(CyGInterfaceScreen, name, screen_method(name))
    CyGInterfaceScreen.__module__ = extensions.__name__
    extensions.CyGInterfaceScreen = CyGInterfaceScreen

def bind_globe(extensions, read_registry, option_name):
    import json
    from operator import index

    class CyGlobeLayer:
        __slots__ = ('_ordinal', '_row')
        def __init__(self, ordinal, row):
            self._ordinal = ordinal
            self._row = row
        def getButtonStyle(self):
            return None if self._row is None else self._row['Style']
        def getName(self):
            if self._row is None:
                raise ValueError("empty globe layer")
            return self._row['Name']
        def getNumOptions(self):
            return 0 if self._row is None else self._row['Options']
        def getOptionName(self, option):
            option = index(option)
            if self._row is None:
                return _Unicode('')
            return _Unicode(option_name(self._ordinal, option))

    class CyGlobeLayerManager:
        __slots__ = ('_rows',)
        def __init__(self):
            self._rows = json.loads(read_registry())
        def getNumLayers(self):
            return len(self._rows)
        def getLayer(self, ordinal):
            ordinal = index(ordinal)
            if ordinal == -1:
                return CyGlobeLayer(ordinal, None)
            if not 0 <= ordinal < len(self._rows):
                raise IndexError("globe layer outside the active registry")
            return CyGlobeLayer(ordinal, self._rows[ordinal])

    for cls in (CyGlobeLayerManager, CyGlobeLayer):
        if cls.__name__ in extensions.__dict__:
            raise RuntimeError(cls.__name__ + " already has an owner")
        cls.__module__ = extensions.__name__
        setattr(extensions, cls.__name__, cls)

def bind_map_manager(extensions, request_default, write):
    if 'CyPythonMgr' in extensions.__dict__:
        raise RuntimeError("CyPythonMgr already has an owner")
    class CyPythonMgr:
        __slots__ = ()
        def allowDefaultImpl(self):
            request_default()
        def debugMsg(self, data):
            write(False, data if isinstance(data, bytes) else data.encode('utf-8'))
        def errorMsg(self, data):
            write(True, data if isinstance(data, bytes) else data.encode('utf-8'))
        def debugMsgWide(self, data):
            write(False, data.encode('utf-8'))
        def errorMsgWide(self, data):
            write(True, data.encode('utf-8'))
    CyPythonMgr.__module__ = extensions.__name__
    extensions.CyPythonMgr = CyPythonMgr

def bind_popup(extensions, submit):


    class CyPopupInfo:
        __slots__ = ('_fields', '_buttons')
        def __init__(self):
            self._fields, self._buttons = {}, []
        def addPythonButton(self, text, art):
            self._buttons.append((text, art))
        def addPopup(self, player):
            submit(self._fields, self._buttons, player)
    def setter(key):
        def store(self, value):
            self._fields[key] = value
        return store
    for name, key in {'setButtonPopupType':'kind','setData1':'d1','setData2':'d2','setData3':'d3',
                      'setFlags':'flags','setOption1':'o1','setOption2':'o2','setText':'text',
                      'setOnFocusPythonCallback':'focus','setOnClickedPythonCallback':'click',
                      'setPythonModule':'module'}.items():
        setattr(CyPopupInfo, name, setter(key))
    if 'CyPopupInfo' in extensions.__dict__:
        raise RuntimeError("CyPopupInfo already has a provider")
    CyPopupInfo.__module__ = extensions.__name__
    extensions.CyPopupInfo = CyPopupInfo

def _missing_sdk_object(value):
    if value is None:
        return True
    is_none = getattr(value, "isNone", None)
    return is_none is not None and is_none()

def _empty_plot(extensions):


    cls = extensions.CyPlot
    return cls() if hasattr(cls, "isNone") else None

def _sdk_enum(value, family):


    if isinstance(value, family):
        return int(value)
    if isinstance(value, int) and not isinstance(value, (bool, family.__base__)):
        return int(value)
    raise TypeError("expected " + family.__name__ + " or integer ID")

def bind_view(extensions, read, set_selection_ready, sound_api, encode_narrow, set_city_tab, focus_city, set_visibility, borrow_camera_zoom, soundtrack):


    class CyCamera:
        __slots__ = ('_set_zoom',)
        def __init__(self):

            self._set_zoom = borrow_camera_zoom()
        def SetZoom(self, value, /): return self._set_zoom(value)
        def GetZoom(self): return read()[0]
        def GetBaseTurn(self): return read()[1]
        def GetBasePitch(self): return read()[2]

    def plot_color_name(name):
        if type(name) is bytes:
            return name
        if type(name) is _NarrowText:
            return name.encode('latin_1')
        if type(name) is str:
            return encode_narrow(name)
        raise TypeError("plot color requires a narrow SDK name")

    class CyEngine:
        __slots__ = ('_receiver',)
        def triggerEffect(self, effect, point): return _trigger_effect(effect, point)
        def addColoredPlotAlt(self, x, y, style, layer, color, alpha, /):
            return _append_landscape_mark(False, x, y, _sdk_enum(style, extensions.PlotStyles),
                                          _sdk_enum(layer, extensions.PlotLandscapeLayers), plot_color_name(color), alpha)
        def fillAreaBorderPlotAlt(self, x, y, layer, color, alpha, /):
            return _append_landscape_mark(True, x, y, 0, _sdk_enum(layer, extensions.AreaBorderLayers),
                                          plot_color_name(color), alpha)
        def clearColoredPlots(self, layer):
            return _clear_landscape_layer(_sdk_enum(layer, extensions.PlotLandscapeLayers), False)
        def clearAreaBorderPlots(self, layer):
            return _clear_landscape_layer(_sdk_enum(layer, extensions.AreaBorderLayers), True)
        def isGlobeviewUp(self): return read()[6]

    def asset_name(value):
        return encode_narrow(value) if isinstance(value, str) else value

    class CyInterface:
        __slots__ = ()
        def playGeneralSound(self, name): return _play_general_sound(asset_name(name))
        def playGeneralSoundAtPlot(self, name, plot):
            return _play_general_sound_at_plot(asset_name(name), plot)
        def lookAtCityBuilding(self, city, building): return focus_city(city, building)
        def lookAtCityOffset(self, city): return _look_at_city_offset(city)
        def isInMainMenu(self): return read()[7]
        def isFocused(self): return _is_focused()
        def isFocusedWidget(self): return _is_focused_widget()
        def setWorldBuilder(self, on): return _set_world_builder(bool(on))
        def isCityScreenUp(self): return _city_screen_up()
        def isDirty(self, item): return _interface_dirty(_sdk_enum(item, extensions.InterfaceDirtyBits), None)
        def setDirty(self, item, value):
            _interface_dirty(_sdk_enum(item, extensions.InterfaceDirtyBits), bool(value))
        def addMessage(self, player, force, length, text, sound, kind, icon, color, x, y, offscreen, onscreen):
            return _add_message(_sdk_enum(player, extensions.PlayerTypes), force, length, text,
                                asset_name(sound), _sdk_enum(kind, extensions.InterfaceMessageTypes),
                                asset_name(icon), _sdk_enum(color, extensions.ColorTypes),
                                x, y, offscreen, onscreen)
        def addImmediateMessage(self, text, sound):


            gc = extensions.CyGlobalContext()
            return self.addMessage(gc.getGame().getActivePlayer(), True, gc.getEVENT_MESSAGE_TIME(),
                                   text, sound, extensions.InterfaceMessageTypes.MESSAGE_TYPE_DISPLAY_ONLY,
                                   None, -1, -1, -1, False, False)
        def addCombatMessage(self, player, text):
            return _add_combat_message(_sdk_enum(player, extensions.PlayerTypes), text)
        def setSoundSelectionReady(self, ready): return set_selection_ready(ready)
        def DoSoundtrack(self, name):
            return soundtrack(_audio_2d_ordinal(b'' if name is None else asset_name(name)))
        def getCityTabSelectionRow(self): return read()[5]
        def setCityTabSelectionRow(self, tab): return set_city_tab(tab)
        def noTechSplash(self): return read()[4]
        def getShowInterface(self): return extensions.InterfaceVisibility(read()[3])
        def setShowInterface(self, mode): return set_visibility(_sdk_enum(mode, extensions.InterfaceVisibility))

    class CyAudioGame:
        __slots__ = ()
        def Play2DSound(self, name):
            return sound_api["play2"](_audio_2d_ordinal(b'' if name is None else asset_name(name)))
        def Play2DSoundWithId(self, ordinal): return sound_api["play2"](ordinal)
        def Play3DSound(self, name, x, y, z):
            return sound_api["play3"](_audio_3d_ordinal(b'' if name is None else asset_name(name)), x, y, z)
        def Play3DSoundWithId(self, ordinal, x, y, z):
            return sound_api["play3"](ordinal, x, y, z)
        def Is2DSoundPlaying(self, handle, name):
            return sound_api["is2"](handle, _audio_2d_ordinal(b'' if name is None else asset_name(name)))
        def Is3DSoundPlaying(self, handle, name):
            return sound_api["is3"](handle, _audio_3d_ordinal(b'' if name is None else asset_name(name)))
        def Set3DSoundPosition(self, handle, x, y, z):
            return sound_api["position"](handle, x, y, z)
        def Set2DSoundVolume(self, handle, gain): return sound_api["volume"](handle, gain)
        def Destroy2DSound(self, handle): return sound_api["destroy"](handle)
        Set3DSoundVolume = Set2DSoundVolume
        Destroy3DSound = Destroy2DSound

    if "getChtLvl" in extensions.__dict__:
        raise RuntimeError("getChtLvl already has an owner")
    extensions.getChtLvl = _cheat_enabled

    for cls in (CyCamera, CyEngine, CyInterface, CyAudioGame):
        if cls.__name__ in extensions.__dict__:
            raise RuntimeError(cls.__name__ + " already has an owner")
        cls.__module__ = extensions.__name__
        setattr(extensions, cls.__name__, cls)

def bind_hud_queries(extensions, query, measure, help_source):
    class CyStatistics:
        __slots__ = ()
    def statistic(name, indexed, convert=int):
        def read(self, *args):
            if not isinstance(self, CyStatistics) or len(args) != (2 if indexed else 1):
                raise TypeError("invalid CyStatistics receiver or arguments")
            if any(type(value) is not int for value in args):
                raise TypeError("statistics ids must be integers")
            return convert(query(name, *args)[0])
        return read

    for name in ('getPlayerNumCitiesBuilt', 'getPlayerNumCitiesRazed',
                 'getPlayerNumGoldenAges', 'getPlayerTimePlayed'):
        setattr(CyStatistics, name, statistic(name, False))
    for name in ('getPlayerNumUnitsBuilt', 'getPlayerNumUnitsKilled',
                 'getPlayerNumUnitsLost', 'getPlayerNumBuildingsBuilt'):
        setattr(CyStatistics, name, statistic(name, True))
    CyStatistics.getPlayerReligionFounded = statistic('getPlayerReligionFounded', True, bool)
    CyStatistics.__module__ = extensions.__name__
    extensions.CyStatistics = CyStatistics



    engine = extensions.CyEngine
    def engine_init(self):
        self._receiver = query('renderReceiver')[0]
    engine.__init__ = engine_init
    def visibility_accessors(bit):
        def get(self):
            return bool(query('readRenderBit', self._receiver, bit)[0])
        def set_value(self, value):
            query('setRenderBit' if value else 'clearRenderBit', self._receiver, bit)
        return get, set_value
    for field, bit in (('CityBillboard', 0x80000), ('UnitFlag', 0x2000),
                       ('SelectionCursor', 0x10000), ('Culture', 0x20000)):
        get, set_value = visibility_accessors(bit)
        setattr(engine, 'get' + field + 'Visibility', get)
        setattr(engine, 'set' + field + 'Visibility', set_value)
    iface = extensions.CyInterface
    reading_help = False
    def get_help(self):
        nonlocal reading_help
        if reading_help:
            raise RuntimeError("recursive getHelpString")
        reading_help = True
        try:
            text, action = help_source()
            if action is not None:
                import CvGameInterface
                text += CvGameInterface.getWidgetHelp(action)
            return text
        finally:
            reading_help = False
    def just_look_at(self, point, /):
        if not isinstance(point, extensions.NiPoint3):
            raise TypeError("JustLookAt requires a NiPoint3")
        if query('hasMapCamera')[0]:
            _just_look_at_point(point)
    def just_look_at_plot(self, plot):
        if plot is None:
            return
        if not isinstance(plot, extensions.CyPlot):
            raise TypeError("JustLookAtPlot requires a CyPlot")
        just_look_at(self, plot.getPoint())
    def look_at_unit(self, unit, /):


        if not isinstance(unit, extensions.CyUnit):
            raise TypeError("LookAtUnit requires a CyUnit")
        just_look_at_plot(self, unit.plot())
    def camera_angle(name, published):
        def get(self):
            bits, live = query(name)
            return struct.unpack('<f', struct.pack('<i', bits))[0] if live else published(self)
        return get
    def camera_call(name):
        def call(self, value, /):
            query(name, struct.unpack('<i', struct.pack('<f', value))[0])
        return call
    for method, name in (('GetBaseTurn', 'cameraBaseTurn'), ('GetBasePitch', 'cameraBasePitch')):
        setattr(extensions.CyCamera, method, camera_angle(name, getattr(extensions.CyCamera, method)))
    for method, name in (('SetBaseTurn', 'cameraSetBaseTurn'), ('SetBasePitch', 'cameraSetBasePitch'),
                         ('MoveBaseTurnLeft', 'cameraTurnLeft'), ('MoveBaseTurnRight', 'cameraTurnRight'),
                         ('ZoomIn', 'cameraZoomIn'), ('ZoomOut', 'cameraZoomOut')):
        setattr(extensions.CyCamera, method, camera_call(name))
    extensions.CyCamera.JustLookAt = just_look_at
    extensions.CyCamera.JustLookAtPlot = just_look_at_plot
    extensions.CyCamera.LookAtUnit = look_at_unit
    extensions.isMouseOverGameSurface = lambda: bool(query("isMouseOverGameSurface")[0])
    def focus_game_surface():
        query("setFocusToCVG")
    extensions.setFocusToCVG = focus_game_surface
    iface.getHelpString = get_help
    iface.determineWidth = lambda self, text: measure(text)
    def scalar(name, convert):
        def get(self):
            return convert(query(name)[0])
        return get
    extensions.CyGlobeLayerManager.getCurrentLayerID = scalar('getCurrentLayerID', int)
    def current_globe_option(layer):
        return query('getCurrentOption', layer._ordinal)[0]
    extensions.CyGlobeLayer.getCurrentOption = current_globe_option
    for name in ('shouldDisplayReturn', 'shouldDisplayWaitingOthers', 'shouldDisplayEndTurn',
                 'shouldDisplayWaitingYou', 'shouldDisplayEndTurnButton', 'shouldDisplayFlag',
                 'shouldDisplayUnitModel', 'shouldShowResearchButtons', 'isCitySelection', 'isOneCitySelected',
                 'altKey', 'ctrlKey', 'shiftKey', 'mirrorsSelectionGroup', 'isScoresVisible',
                 'isScoresMinimized', 'isOOSVisible', 'checkFlashUpdate', 'isInAdvancedStart', 'isLeftMouseDown', 'isRightMouseDown'):
        setattr(iface, name, scalar(name, bool))
    for name in ('getLengthSelectionList', 'getPlotListColumn', 'getPlotListOffset', 'getNumVisibleUnits',
                 'getNumCachedInterfacePlotUnits', 'getNumOrdersQueued'):
        setattr(iface, name, scalar(name, int))
    def toggle(name):
        def invoke(self):
            query(name)
        return invoke
    for name in ('toggleBareMapMode', 'toggleYieldVisibleMode', 'toggleScoresVisible', 'toggleScoresMinimized'):
        setattr(iface, name, toggle(name))
    def indexed(name, convert):
        def get(self, ordinal):
            return convert(query(name, ordinal)[0])
        return get
    def actions(self):
        count, _ = query('prepareActionCache')
        candidates = (query('cachedVisibleAction', i) for i in range(count))
        return tuple(action for action, enabled in candidates if enabled)
    iface.getActionsToShow = actions
    iface.canHandleAction = lambda self, action, visible: bool(query('canHandleAction', action, int(visible))[0])
    iface.isFlashingPlayer = indexed('isFlashingPlayer', bool)
    iface.shouldFlash = indexed('shouldFlash', bool)
    def check_flash_reset(self, player):
        query('checkFlashReset', player)
    iface.checkFlashReset = check_flash_reset
    iface.countEntities = indexed('countEntities', int)
    iface.canCreateGroup = lambda self: not self.mirrorsSelectionGroup()
    iface.canDeleteGroup = lambda self: self.getLengthSelectionList() > 1 and self.mirrorsSelectionGroup()
    iface.getOrderNodeData1 = indexed('getOrderNodeData1', int)
    iface.getOrderNodeType = indexed('getOrderNodeType', extensions.OrderTypes)
    iface.getOrderNodeSave = indexed('getOrderNodeSave', bool)
    iface.getInterfaceMode = scalar('getInterfaceMode', extensions.InterfaceModeTypes)
    def set_mode(self, mode):
        query('setInterfaceMode', _sdk_enum(mode, extensions.InterfaceModeTypes))
    iface.setInterfaceMode = set_mode
    def interface_plot(self, method):
        x, y = query(method)
        return extensions.CyMap().plot(x, y) if x >= 0 and y >= 0 else None
    def set_busy(self, on):
        query("setBusy", int(bool(on)))
    iface.setBusy = set_busy
    iface.getGotoPlot = lambda self: interface_plot(self, 'getGotoPlot')
    def mouse_over_plot(self):
        x, y = query('getMouseOverPlot')
        return extensions.CyMap().plot(x, y) if x >= 0 and y >= 0 else _empty_plot(extensions)
    iface.getMouseOverPlot = mouse_over_plot
    def mouse_position(self):
        x, y = query("getMousePos")
        return types.SimpleNamespace(x=x, y=y)
    iface.getMousePos = mouse_position
    iface.getEndTurnState = scalar('getEndTurnState', extensions.EndTurnButtonStates)
    def head_city(self):
        owner, ident = query('getHeadSelectedCity')
        return extensions.CyGlobalContext().getPlayer(owner).getCity(ident) if owner >= 0 else None
    def resolve_unit(owner, ident):
        if owner < 0:
            return None
        unit = extensions.CyGlobalContext().getPlayer(owner).getUnit(ident)
        return None if _missing_sdk_object(unit) else unit
    def city_ref(city):
        if not isinstance(city, extensions.CyCity):
            raise TypeError("expected a CyCity")
        return (-1, -1) if _missing_sdk_object(city) else (city.getOwner(), city.getID())
    def select_city(self, city, test_production):
        query("selectCityTestProduction" if test_production else "selectCity", *city_ref(city))
    def add_city(self, city):
        query("addSelectedCity", *city_ref(city))
    def clear_cities(self):
        query("clearSelectedCities")
    def select_unit(self, unit, clear, toggle, sound):
        _select_unit(unit, bool(clear), bool(toggle), bool(sound))
    def select_group(self, unit, shift, ctrl, alt):
        _select_group(unit, bool(shift), bool(ctrl), bool(alt))
    def select_hot_key_unit(self, number):
        query("selectHotKeyUnit", number)
    iface.selectUnit = select_unit
    iface.selectGroup = select_group
    iface.selectHotKeyUnit = select_hot_key_unit
    iface.selectCity = select_city
    iface.addSelectedCity = add_city
    iface.clearSelectedCities = clear_cities
    iface.isCitySelected = lambda self, city: bool(query("isCitySelected", *city_ref(city))[0])
    iface.getHeadSelectedCity = head_city
    iface.getHeadSelectedUnit = lambda self: resolve_unit(*query('getHeadSelectedUnit'))
    iface.getSelectionUnit = lambda self, index: resolve_unit(*query('getSelectionUnit', index))
    def selection_plot(self):
        value = self.getHeadSelectedCity() or self.getHeadSelectedUnit()
        return value.plot() if value is not None else _empty_plot(extensions)
    iface.getSelectionPlot = selection_plot
    def cache_plot(self, plot):
        if _missing_sdk_object(plot):
            query('cacheInterfacePlotUnits', -1, -1)
        else:
            query('cacheInterfacePlotUnits', plot.getX(), plot.getY())
    def cached_unit(self, index):
        return resolve_unit(*query('getCachedInterfacePlotUnit', index))
    def interface_plot_unit(self, plot, index):
        ref = _interface_plot_unit(plot, index)
        if ref is None:
            return None
        owner, ident = ref
        return extensions.CyGlobalContext().getPlayer(owner).getUnit(ident)
    iface.getInterfacePlotUnit = interface_plot_unit
    iface.cacheInterfacePlotUnits = cache_plot
    iface.getCachedInterfacePlotUnit = cached_unit

def script_error_popup(extensions, text):
    popup = extensions.CyPopup(-1, extensions.EventContextTypes.NO_EVENTCONTEXT, True)
    popup.setHeaderString("Python Exception", 1 << 2)
    popup.setBodyString(text, 1 << 0)
    popup.launch(True, extensions.PopupStates.POPUPSTATE_IMMEDIATE)

def start_application(extensions):


    global _prior_streams
    _prior_streams = sys.stdout, sys.stderr, sys.excepthook
    mgr = extensions.CyPythonMgr()
    class Stream(io.TextIOBase):
        encoding = 'utf-8'
        def __init__(self, sink):
            self.sink = sink
        def writable(self):
            return True
        def write(self, text):
            if self.closed:
                raise ValueError('write to closed Python log')
            self.sink(text)
            return len(text)
    sys.stdout = Stream(mgr.debugMsgWide)
    sys.stderr = Stream(mgr.errorMsgWide)

def end_application(extensions):
    global _prior_streams
    sys.stdout, sys.stderr, sys.excepthook = _prior_streams
    del _prior_streams
