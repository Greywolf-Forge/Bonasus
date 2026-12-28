class _ScenarioDocument:
    def __init__(self, path, original):
        import os
        self.path = os.path.abspath(path)
        self.original = self.content = original

    def matches(self, name):
        import os
        return not isinstance(name, int) and os.path.abspath(os.fsdecode(name)) == self.path

    def open(self, name, mode, buffering, *args, **kwargs):
        if args or kwargs or mode not in ('rb', 'wb', 'ab'):
            raise ValueError('unsupported scenario open mode %r' % (mode,))
        if mode == 'rb':
            return io.BytesIO(self.content)
        return _ScenarioOutput(self, mode)


class _ScenarioOutput(io.BytesIO):
    def __init__(self, document, mode):
        self.document = document
        self.append = mode == 'ab'
        super().__init__(document.content if self.append else b'')
        self.seek(0, 2)

    def write(self, data):
        if self.append:
            self.seek(0, 2)
        return super().write(data)

    def close(self):
        if not self.closed:
            self.document.content = self.getvalue()
        super().close()


class _ScenarioTextInput(_AssetTextInput):
    _at_end = False

    def readline(self, size=-1):
        line = super().readline(size)
        if size and not line and self._at_end:


            raise EOFError("repeated end of scenario before a closing token")
        if size:
            self._at_end = not line
        return line

    def seek(self, offset, whence=0):
        self._at_end = False
        return super().seek(offset, whence)


_scenario_input = None
_scenario_selected = None


def _scenario_info(getter, count, tag, ordinal, label):


    if ordinal == -1:
        raise ValueError("Unknown type %r for scenario %s" % (tag, label))
    if not 0 <= ordinal < int(count):
        raise ValueError("scenario %s %r outside active extent %d (index %d)" %
                         (label, tag, count, ordinal))
    info = getter(ordinal)
    if info is None or info.getType() != tag:
        raise ValueError("scenario %s %r does not match the active record at index %d" %
                         (label, tag, ordinal))
    return ordinal


def _scenario_checked(owner, action, *args):


    util = getattr(owner, 'CvUtil', None)
    if util is None or not hasattr(util, 'findInfoTypeNum'):
        return action(owner, *args)
    lookup = util.findInfoTypeNum

    def checked_info(getter, count, tag):
        ordinal = lookup(getter, count, tag)
        if ordinal == -1 and tag in (None, '', 'NONE'):
            return ordinal
        return _scenario_info(getter, count, tag, ordinal, getattr(getter, '__name__', 'Info'))

    util.findInfoTypeNum = checked_info
    try:
        return action(owner, *args)
    finally:
        util.findInfoTypeNum = lookup


def _scenario_references(gc):



    known = set()

    def check(label, family, tag, absent=None):
        key = (family, tag, absent)
        if key in known:
            return
        if tag in (None, '', 'NONE'):
            raise ValueError("scenario %s requires a %s, got %r" % (label, family, tag))
        getter = getattr(gc, 'get' + family + 'Info')
        count = getattr(gc, 'getNum' + family + 'Infos')()
        ordinal = gc.getInfoTypeForString(tag)
        if absent is not None and ordinal == -1 and ordinal == int(absent):
            print("WorldBuilder: %s %r resolves to %s (%d)" %
                  (label, tag, absent, ordinal), file=sys.stderr)
            return
        _scenario_info(getter, count, tag, ordinal, label + ' ' + family)
        known.add(key)

    def validate(body, label, lists=(), fields=(), nullable=()):
        for attr, family in lists:
            for tag in getattr(body, attr, ()):
                check(label, family, tag)
        for attr, family in fields:
            tag = getattr(body, attr, None)
            if tag not in (None, '', 'NONE'):
                check(label, family, tag)
        for attr, family, absent in nullable:
            tag = getattr(body, attr, None)
            if tag not in (None, '', 'NONE'):
                check(label + ' ' + attr, family, tag, absent)

    return validate


def _scenario_vassal_master(relation):


    master = relation
    if isinstance(relation, (list, tuple)):
        if len(relation) != 2 or type(relation[1]) is not bool:
            raise ValueError("invalid scenario vassal relation %r" % (relation,))
        master = relation[0]
    if not isinstance(master, int) or isinstance(master, bool):
        raise ValueError("invalid scenario vassal master team %r" % (master,))
    return master


def _scenario_forget(owner):


    for attr in ('lastFileRead', 'lastFileChecked'):
        if hasattr(owner, attr):
            setattr(owner, attr, None)


def scenario_read(path, data):
    global _scenario_input, _scenario_selected
    if _scenario_input is not None:
        raise RuntimeError("a scenario is already being read")
    owner = sdk_module('CvWBInterface', True)
    if owner is None:
        raise ImportError("CvWBInterface")
    source = _scenario_selected
    if source is None or not source.matches(path) or source.original != data:
        _scenario_forget(owner)
        source = _ScenarioDocument(path, data)
    _scenario_selected = None
    _scenario_input = source
    try:
        result = _scenario_checked(owner, _read_worldbuilder, path)
        _scenario_selected = source
        return result
    except BaseException:

        _scenario_forget(owner)
        raise
    finally:
        _scenario_input = None


def _read_worldbuilder(owner, path):
    status = owner.readDesc((path,))
    if status == -1:
        raise ValueError('CvWBInterface.readDesc rejected ' + path)
    game = owner.getGameData()
    players = owner.getPlayerData()
    names = owner.getPlayerDesc()
    mod = owner.getModPath()
    from CvPythonExtensions import CyGlobalContext, ReligionTypes
    gc = CyGlobalContext()
    result = dict(Game=tuple(map(operator.index, game)), Players=tuple(map(operator.index, players)),
                  Names=names, Mod=mod, Slots=gc.getMAX_CIV_PLAYERS())



    descriptor = getattr(owner, 'WBDesc', None)
    if descriptor is None or not all(hasattr(descriptor, attr) for attr in
                                     ('mapDesc', 'plotDesc', 'playersDesc', 'teamsDesc', 'signDesc')):
        return result
    m = descriptor.mapDesc
    slots = gc.getMAX_PLAYERS()
    teams = gc.getMAX_TEAMS()
    def bound(value, count, label):
        if not 0 <= int(value) < count:
            raise ValueError("scenario %s %r outside active extent %d" % (label, value, count))

    def point(x, y):
        bound(x, m.iGridW, "plot x")
        bound(y, m.iGridH, "plot y")



    owners = set()

    def asset_owner(slot, label):
        bound(slot, slots, label)
        if int(slot) < result['Slots']:
            owners.add(int(slot))

    validate = _scenario_references(gc)
    for plot in descriptor.plotDesc:
        point(plot.iX, plot.iY)
        validate(plot, "plot (%d,%d)" % (plot.iX, plot.iY), fields=(
            ('terrainType', 'Terrain'), ('bonusType', 'Bonus'), ('featureType', 'Feature'),
            ('improvementType', 'Improvement'), ('routeType', 'Route')))
        for body in plot.unitDescs:
            asset_owner(body.owner, "unit owner")
            point(body.plotX, body.plotY)
            validate(body, "unit (%d,%d)" % (body.plotX, body.plotY),
                     lists=(('promotionType', 'Promotion'),),
                     fields=(('unitType', 'Unit'), ('leaderUnitType', 'Unit')))
        city = plot.cityDesc
        if city is not None:
            asset_owner(city.owner, "city owner")
            point(city.plotX, city.plotY)
            validate(city, "city (%d,%d)" % (city.plotX, city.plotY), lists=(
                ('bldgType', 'Building'), ('religions', 'Religion'), ('holyCityReligions', 'Religion'),
                ('corporations', 'Corporation'), ('headquarterCorporations', 'Corporation'),
                ('freeSpecialists', 'Specialist')), fields=(
                ('productionUnit', 'Unit'), ('productionBuilding', 'Building'),
                ('productionProject', 'Project'), ('productionProcess', 'Process')))
    for index, player in enumerate(descriptor.playersDesc):
        if player.iStartingX != -1 and player.iStartingY != -1:
            point(player.iStartingX, player.iStartingY)
        for other, _ in player.aaiAttitudeExtras:
            bound(other, slots, "player attitude")
        for option, civic in player.aaiCivics:
            bound(option, gc.getNumCivicOptionInfos(), "civic option")
            bound(civic, gc.getNumCivicInfos(), "civic")


        validate(player, "player %d" % index,
                 nullable=(('stateReligion', 'Religion', ReligionTypes.NO_RELIGION),))
        if player.szStartingEra:
            _scenario_info(gc.getEraInfo, gc.getNumEraInfos(), player.szStartingEra,
                           gc.getInfoTypeForString(player.szStartingEra), "player %d era" % index)
    for index, team in enumerate(descriptor.teamsDesc):
        validate(team, "team %d" % index, lists=(('techTypes', 'Tech'), ('projectType', 'Project')))
        for field in ("bContactWithTeamList", "bWarWithTeamList", "bPermanentWarPeaceList",
                      "bOpenBordersWithTeamList", "bDefensivePactWithTeamList"):
            for other in getattr(team, field):
                bound(other, teams, "team relation")
        for relation in team.bVassalOfTeamList:
            bound(_scenario_vassal_master(relation), teams, "vassal master team")
        for other, _ in team.aaiEspionageAgainstTeams:
            bound(other, teams, "espionage team")
    for sign in descriptor.signDesc:
        point(sign.iPlotX, sign.iPlotY)
        if int(sign.playerType) != -1:
            bound(sign.playerType, slots, "sign owner")
    if m.numSignsWritten != len(descriptor.signDesc):
        raise ValueError("incomplete WorldBuilder signs")


    result.update(Descriptor=True, Width=m.iGridW, Height=m.iGridH, Owners=sorted(owners),
                  Plots=m.numPlotsWritten, ReadPlots=len(descriptor.plotDesc))
    return result


def scenario_apply(path, operation):
    global _scenario_input, _scenario_selected
    if _scenario_selected is None or not _scenario_selected.matches(path) or _scenario_input is not None:
        raise RuntimeError("WorldBuilder operation has no matching selected source")
    _scenario_input = _scenario_selected
    try:
        return _scenario_checked(sdk_module('CvWBInterface', True), _scenario_apply, path, operation)
    finally:
        _scenario_input = None
        if operation in ('items', 'starts'):
            _scenario_selected = None


def _scenario_apply(owner, path, operation):
    if operation == 'map':
        if owner.readDesc((path,)) == -1:
            raise ValueError('CvWBInterface.readDesc rejected ' + path)
        return owner.applyMapDesc()
    if operation == 'items':
        return owner.applyInitialItems()
    if operation == 'starts':
        return owner.getAssignedStartingPlots()
    raise ValueError('unknown WorldBuilder operation')

def bind_map_rebuild(extensions):


    def rebuild(receiver, w, h, *args):
        *coordinates, world, climate, sea, count, options = args
        gc = extensions.CyGlobalContext()
        for value, bound in ((world, gc.getNumWorldInfos()), (climate, gc.getNumClimateInfos()),
                             (sea, gc.getNumSeaLevelInfos())):
            if not 0 <= int(value) < bound:
                raise ValueError("CyMap.rebuild uses an unknown SDK Info ordinal")
        return scenario_rebuild(receiver, w, h, *coordinates, int(world), int(climate), int(sea),
                                count, options)
    extensions.CyMap.rebuild = rebuild


def bind_builder_tools(extensions, invoke):
    class BorrowedTab(extensions.CyGTabCtrl):
        __slots__ = ()
        def __init__(self, handle):
            self._dialog = handle
        def destroy(self):
            invoke(self._dialog, "tool.destroy", ())
        def setNumColumns(self, n):
            return invoke(self._dialog, "tool.setNumColumns", (int(n),))
        def addTabSection(self, title):
            return invoke(self._dialog, "tool.addTabSection", (title,))
        def getActiveTab(self):
            return invoke(self._dialog, "tool.getActiveTab", ())
        def setActiveTab(self, tab):
            return invoke(self._dialog, "tool.setActiveTab", (tab,))
        def enable(self, value):
            return invoke(self._dialog, "tool.enable", (bool(value),))
        def isEnabled(self):
            return bool(invoke(self._dialog, "tool.isEnabled", ()))
    def getter(name):
        def get(index):
            value = invoke(0, "tool." + name, (int(index),))
            return value - (1 << 32) if value & (1 << 31) else value
        return get
    for name in ("getASUnit", "getASBuilding", "getASRoute", "getASImprovement"):
        setattr(extensions,name,getter(name))
    def bind(name):
        def call():
            result = invoke(0, "tool."+name, ())
            return BorrowedTab(result) if name.startswith("getWBTool") else None
        return call
    def init_diplomacy(title, first, second):
        invoke(0, "tool.initWBDiplomacyCtrl", (title, first, second))
    extensions.initWBDiplomacyCtrl = init_diplomacy
    for name in ("getWBToolDiplomacyTabCtrl", "destroyWBDiplomacyCtrl",
                 "saveDiplomacySettings", "setDiplomacySettings",
                 "initWBToolEditCtrl", "getWBToolEditTabCtrl", "initWBToolPlayerControl", "getWBToolNormalPlayerTabCtrl",
                 "getWBToolNormalMapTabCtrl", "getWBToolAdvancedStartTabCtrl",
                 "initWBToolAdvancedStartControl", "addWBPlayerControlTabs",
                 "addWBAdvancedStartControlTabs", "setWBInitialCtrlTabPlacement"):
        setattr(extensions, name, bind(name))
    def flag_call(name):
        def call(flag):
            invoke(0, "tool." + name, (bool(flag),))
        return call
    for name in ("initWBToolEditCtrlTab", "refreshWBEditCtrlReligionButtons",
                 "refreshWBEditCtrlCorporationButtons"):
        setattr(extensions, name, flag_call(name))
    return BorrowedTab
