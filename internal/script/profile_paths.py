# SPDX-License-Identifier: MIT




def _bind_profile_paths():
    import codecs
    import json
    import shutil
    global _asset_filename, _asset_open
    host = _host_os
    path = host.path
    layout = json.loads(host.environ['X5_CAMPAIGN_VIEW'])
    base = layout['BTS']
    session = host.environ['X5_CAMPAIGN_DIR']
    profile = host.environ.get('X5_CAMPAIGN_PROFILE') or session
    original_open = _asset_open
    native_separators = _asset_filename

    def key(name):
        return path.normcase(path.normpath(name))

    private = tuple(key(path.realpath(root)) for root in (profile, session))
    mounts = {key(name): target for name, target in layout['Paths'].items()}

    def absolute(name):
        value = host.fsdecode(native_separators(name))
        return path.abspath(path.join(base, value))

    def resolve(name, write=False):
        if not isinstance(name, (str, bytes, host.PathLike)):
            return name
        value = absolute(name)
        match = key(value)
        for source, target in mounts.items():
            if match == source or match.startswith(source + host.sep):
                value = target + value[len(source):]
                break
        if write:
            dest = key(path.realpath(value))
            if not any(dest == root or dest.startswith(root + host.sep) for root in private):
                raise PermissionError(13, 'outside the active campaign profile', name)
        return host.fsencode(value) if isinstance(name, bytes) else value

    def asset_open(name, mode='r', *args, **kwargs):
        return original_open(resolve(name, any(c in mode for c in 'wax+')), mode, *args, **kwargs)

    def descriptor_open(name, flags, *args, **kwargs):
        write = flags & (host.O_WRONLY | host.O_RDWR | host.O_CREAT | host.O_APPEND | host.O_TRUNC)
        return host.open(resolve(name, write), flags, *args, **kwargs)

    def route(action, write=False):
        def apply(name, *args, **kwargs):
            return action(resolve(name, write), *args, **kwargs)
        return apply

    def move(action):
        def apply(src, dst, *args, **kwargs):
            return action(resolve(src, True), resolve(dst, True), *args, **kwargs)
        return apply

    def listing(name='.'):
        if isinstance(name, int):
            return host.listdir(name)
        folder = key(absolute(name))
        items = host.listdir(resolve(name))
        seen = {key(host.fsdecode(item)) for item in items}
        for source in layout['Paths']:
            leaf = path.basename(source)
            if key(path.dirname(source)) == folder and key(leaf) not in seen:
                items.append(host.fsencode(leaf) if isinstance(name, bytes) else leaf)
        return items

    def walk(top, *args, **kwargs):
        actual = resolve(top)
        for folder, dirs, files in host.walk(actual, *args, **kwargs):
            yield top + folder[len(actual):], dirs, files

    def copy(action):
        def apply(src, dst, *args, **kwargs):
            return action(resolve(src), resolve(dst, True), *args, **kwargs)
        return apply

    def codec_open(filename, mode='r', *args, **kwargs):
        return codecs.open(resolve(filename, any(c in mode for c in 'wax+')), mode, *args, **kwargs)


    def library(module, **functions):
        view = _types.ModuleType(module.__name__)
        view.__dict__.update(vars(module))
        view.__dict__.update(functions)
        _asset_libraries[module.__name__] = view

    def abspath(name):
        value = absolute(name)
        return host.fsencode(value) if isinstance(name, bytes) else value

    _asset_filename = resolve
    _asset_open = asset_open
    _asset_os.getcwd = lambda: base
    _asset_os.getcwdb = lambda: host.fsencode(base)
    _asset_os.path.abspath = abspath
    _asset_os.open = descriptor_open
    _asset_os.listdir = listing
    _asset_os.walk = walk
    library(codecs, open=codec_open)
    library(shutil, move=move(shutil.move), rmtree=route(shutil.rmtree, True),
            **{func: copy(getattr(shutil, func)) for func in ('copyfile', 'copy', 'copy2', 'copytree')})
    for func in ('mkdir', 'makedirs', 'remove', 'unlink', 'rmdir', 'chmod', 'utime'):
        setattr(_asset_os, func, route(getattr(host, func), True))
    for func in ('rename', 'replace'):
        setattr(_asset_os, func, move(getattr(host, func)))
    for func in ('stat', 'lstat', 'access'):
        setattr(_asset_os, func, route(getattr(host, func)))
    for func in ('getsize', 'getmtime', 'getatime', 'getctime'):
        setattr(_asset_os.path, func, route(getattr(path, func)))

_bind_profile_paths()
