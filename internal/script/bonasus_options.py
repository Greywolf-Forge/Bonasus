# SPDX-License-Identifier: MIT



_fog_option = "BonasusFogOfWarStyle"
_water_option = "BonasusColonizationWater"
_vsync_option = "BonasusVSync"
_limit_option = "BonasusFrameLimit"


_frame_limits = (30, 60, 75, 120, 144, 165, 240, 0)


def _frame_limit_index(limit):
    return 0 if limit is None else _frame_limits.index(limit)


def _add_bonasus_options(screen, text):
    tab = screen.getTabControl()
    tab.attachTabItem("BonasusForm", "Bonasus")
    tab.attachVBox("BonasusForm", "BonasusVBox")
    tab.attachPanel("BonasusVBox", "BonasusPanel")
    tab.setStyle("BonasusPanel", "Panel_Tan15_Style")
    tab.setLayoutFlag("BonasusPanel", "LAYOUT_SIZE_HEXPANDING")
    tab.setLayoutFlag("BonasusPanel", "LAYOUT_SIZE_VEXPANDING")

    from CvPythonExtensions import CyUserProfile

    def label(key):
        return text.getText("TXT_KEY_BONASUS_" + key, ())

    name = _water_option
    enabled = CyUserProfile().getBonasusColonizationWater()
    title = label("WATER_DISABLED" if enabled is None else "WATER")
    help_text = label("WATER_HELP")
    tab.attachVBox("BonasusPanel", "BonasusGraphics")
    tab.attachCheckBox("BonasusGraphics", name, title, "CvOptionsScreenCallbackInterface",
                       "handleBonasusColonizationWater", name, bool(enabled))
    tab.setToolTip(name, help_text)
    if enabled is None:
        tab.setEnabled(name, False)

    vsync, limit = CyUserProfile().getBonasusVSync(), CyUserProfile().getBonasusFrameLimit()
    title, help_text = label("VSYNC"), label("VSYNC_HELP")
    tab.attachCheckBox("BonasusGraphics", _vsync_option, title, screen.callbackIFace,
                       "handleBonasusVSync", _vsync_option, bool(vsync))
    tab.setToolTip(_vsync_option, help_text)

    title, unlimited = label("LIMIT"), label("UNLIMITED")
    help_text = label("LIMIT_HELP")
    choices = tuple([value and "%d FPS" % value or unlimited for value in _frame_limits])
    tab.attachHBox("BonasusGraphics", "BonasusFrameLimitRow")
    tab.attachLabel("BonasusFrameLimitRow", "BonasusFrameLimitLabel", title)
    tab.attachDropDown("BonasusFrameLimitRow", _limit_option, title, choices, screen.callbackIFace,
                       "handleBonasusFrameLimit", _limit_option, _frame_limit_index(limit))
    tab.setToolTip(_limit_option, help_text)
    if vsync is None:
        tab.setEnabled(_vsync_option, False)
        tab.setEnabled(_limit_option, False)

    style = CyUserProfile().getBonasusFogOfWarStyle()
    title, help_text = label("FOG"), label("FOG_HELP")
    choices = (label("FOG_CLASSIC"), label("FOG_MIST"))
    tab.attachHBox("BonasusGraphics", "BonasusFogRow")
    tab.attachLabel("BonasusFogRow", "BonasusFogLabel", title)
    tab.attachDropDown("BonasusFogRow", _fog_option, title, choices, screen.callbackIFace,
                       "handleBonasusFogOfWarStyle", _fog_option, style or 0)
    tab.setToolTip(_fog_option, help_text)
    if style is None:
        tab.setEnabled(_fog_option, False)


    tab.attachHSeparator("BonasusVBox", "BonasusExitSeparator")
    tab.attachHBox("BonasusVBox", "BonasusFooter")
    tab.setLayoutFlag("BonasusFooter", "LAYOUT_HCENTER")
    name = "BonasusOptionsExitButton"
    tab.attachButton("BonasusFooter", name, text.getText("TXT_KEY_PEDIA_SCREEN_EXIT", ()),
                     screen.callbackIFace, "handleExitButtonInput", name)
    tab.setLayoutFlag(name, "LAYOUT_HCENTER")


def _extend_options(module):


    cls = getattr(module, "CvOptionsScreen", None)
    if not all(callable(getattr(cls, name, None)) for name in
               ("interfaceScreen", "getTabControl", "drawOtherTab")):
        return
    original = cls.interfaceScreen

    def interfaceScreen(self):
        result = original(self)
        _add_bonasus_options(self, module.localText)
        return result

    cls.interfaceScreen = interfaceScreen
    refresh = getattr(cls, "refreshScreen", None)
    if callable(refresh):
        def refreshScreen(self):
            result = refresh(self)
            from CvPythonExtensions import CyUserProfile
            tab = self.getTabControl()
            enabled = CyUserProfile().getBonasusColonizationWater()
            tab.setValue(_water_option, bool(enabled))
            tab.setEnabled(_water_option, enabled is not None)
            style = CyUserProfile().getBonasusFogOfWarStyle()
            tab.setValue(_fog_option, style or 0)
            tab.setEnabled(_fog_option, style is not None)
            vsync, limit = CyUserProfile().getBonasusVSync(), CyUserProfile().getBonasusFrameLimit()
            tab.setValue(_vsync_option, bool(vsync))
            tab.setValue(_limit_option, _frame_limit_index(limit))
            tab.setEnabled(_vsync_option, vsync is not None)
            tab.setEnabled(_limit_option, limit is not None)
            return result

        cls.refreshScreen = refreshScreen


def _extend_options_callbacks(module):
    def on_water(args):
        from CvPythonExtensions import CyUserProfile
        CyUserProfile().setBonasusColonizationWater(args[0])
        return 1

    def on_fog(args):
        from CvPythonExtensions import CyUserProfile
        CyUserProfile().setBonasusFogOfWarStyle(args[0])
        return 1

    def on_vsync(args):
        from CvPythonExtensions import CyUserProfile
        CyUserProfile().setBonasusVSync(args[0])
        return 1

    def on_limit(args):
        from CvPythonExtensions import CyUserProfile
        CyUserProfile().setBonasusFrameLimit(_frame_limits[args[0]])
        return 1

    module.handleBonasusVSync = on_vsync
    module.handleBonasusFrameLimit = on_limit
    module.handleBonasusColonizationWater = on_water
    module.handleBonasusFogOfWarStyle = on_fog


_asset_extensions["cvoptionsscreen"] = _extend_options
_asset_extensions["cvoptionsscreencallbackinterface"] = _extend_options_callbacks
