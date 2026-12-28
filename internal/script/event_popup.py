def bind_event_popups(extensions, begin, submit):
    import json
    import operator
    import marshal
    contexts = extensions.EventContextTypes
    states = extensions.PopupStates

    def wide(value):
        if isinstance(value, bytes):
            return value.decode("latin1")
        if not isinstance(value, str):
            raise TypeError("popup control expects text")
        if "\0" in value:
            raise ValueError("NUL in popup control")
        return value

    def narrow(value):
        if not isinstance(value, (str, bytes)):
            raise TypeError("popup expects a narrow string")
        return value.encode("utf-8") if isinstance(value, str) else value

    def units(value):
        return len(value.encode("utf-16-le")) // 2

    def signed(value):
        value = operator.index(value)
        if not -2147483648 <= value <= 2147483647:
            raise OverflowError("popup expects a signed 32-bit integer")
        return value

    def caption_flags(value):


        value = operator.index(value)
        if not -(1 << 31) <= value < 1 << 32:
            raise OverflowError("popup expects 32-bit caption flags")
        return value if value < 1 << 31 else value - (1 << 32)

    class CyPopup:
        def __init__(self, event=-1, context=contexts.NO_EVENTCONTEXT, dynamic=True):
            if context not in (contexts.NO_EVENTCONTEXT, contexts.EVENTCONTEXT_SELF, contexts.EVENTCONTEXT_ALL):
                raise ValueError("invalid popup event context")

            bool(dynamic)
            self._event, self._context = operator.index(event), context
            self._data = ()
            self._form = {"Content": [], "Buttons": []}
            self._edits = {}
            self._choices = {}
            self._spins = {}
            self._pulls = {}
            begin()

        def isNone(self):
            return self._form is None




        def setUserData(self, data):
            if not isinstance(data, tuple):
                raise TypeError("setUserData expects a tuple")
            if self._form is not None:
                self._data = data

        def setSize(self, width, height):
            width, height = operator.index(width), operator.index(height)
            if any(v < -2147483648 or v > 2147483647 for v in (width, height)):
                raise OverflowError("popup size expects signed 32-bit integers")


            if self._form is not None:
                self._form.update(Size=[width, height], HasSize=True)

        def setPosition(self, x, y):
            x, y = operator.index(x), operator.index(y)
            if any(v < -2147483648 or v > 2147483647 for v in (x, y)):
                raise OverflowError("popup position expects signed 32-bit integers")


            if self._form is not None:
                self._form.update(Position=[x, y], HasPosition=True)

        def setHeaderString(self, text, flags):
            text, flags = wide(text), caption_flags(flags)
            if self._form is not None:
                self._form.update(Header=text, HeaderAlign=flags, HeaderSet=True)

        def setBodyString(self, text, flags):
            text, flags = wide(text), caption_flags(flags)
            if self._form is not None:
                self._form["Content"].append(dict(Kind="Body", Text=text, Align=flags))

        def setPythonBodyString(self, text, name, help, flags, /):
            text, help = wide(text), wide(help)
            narrow(name)
            flags = operator.index(flags)
            if not 0 <= flags <= 0xffffffff:
                raise OverflowError("popup expects unsigned 32-bit flags")

            if self._form is not None:
                self._form["Content"].append(dict(Kind="Body", Text=text, Align=1, Help=help))

        def addDDS(self, path, x, y, width, height, /):
            self._image(path, "", x, y, width, height)

        def addPythonDDS(self, path, help, x, y, width, height, /):
            self._image(path, help, x, y, width, height)

        def _image(self, path, help, x, y, width, height):
            path, help = narrow(path).decode("utf-8"), wide(help)
            signed(x), signed(y), signed(width), signed(height)


            if self._form is not None:
                self._form["Content"].append(dict(Kind="Image", Art=path, Help=help))




        def createTable(self, rows, columns, group, /):
            signed(rows), signed(columns), signed(group)

        def setTableCellSize(self, column, pixels, group, /):
            signed(column), signed(pixels), signed(group)

        def setTableYSize(self, row, size, group, /):
            signed(row), signed(size), signed(group)

        def addTableCellText(self, row, column, text, group, /):
            signed(row), signed(column), wide(text), signed(group)

        def addTableCellImage(self, row, column, file, group, /):
            signed(row), signed(column), narrow(file), signed(group)

        def addTableCellDDS(self, row, column, file, x, y, width, height, group, /):
            signed(row), signed(column), narrow(file)
            signed(x), signed(y), signed(width), signed(height), signed(group)

        def completeTableAndAttach(self, group, /):
            signed(group)

        def completeTableAndAttachXY(self, group, x, y, /):
            signed(group), signed(x), signed(y)

        def addSeparator(self):
            self.addFixedSeparator(0)

        def addFixedSeparator(self, space, /):


            space = signed(space)
            if self._form is not None:
                self._form["Content"].append(dict(Kind="Separator", Height=space))

        def createEditBox(self, text, group, /):
            self._edit(text, "", group)

        def createEditBoxXY(self, text, group, x, y, /):
            signed(x), signed(y)
            self._edit(text, "", group)

        def createPythonEditBox(self, text, help, group, /):
            self._edit(text, help, group)

        def createPythonEditBoxXY(self, text, help, group, x, y, /):
            signed(x), signed(y)
            self._edit(text, help, group)

        def _edit(self, text, help, group):
            text, help, group = wide(text), wide(help), signed(group)
            if self._form is None:
                return
            content = self._form["Content"]
            if group < 0 or group == 2147483647 or group in self._edits:
                raise ValueError("invalid or duplicate edit group")

            encoded = text.encode("utf-16-le")


            text = encoded[:512].decode("utf-16-le", errors="ignore")
            edit = dict(Kind="Edit", Text=text, Help=help, Group=group, MaxChars=256, PreferredChars=32)
            self._edits[group] = edit
            content.append(edit)

        def setEditBoxMaxCharCount(self, maximum, preferred, group):
            maximum, preferred, group = signed(maximum), signed(preferred), signed(group)
            if self._form is None:
                return
            edit = self._edits.get(group)

            if edit is None or maximum == -1:
                return

            if maximum >= units(edit["Text"]):
                edit["MaxChars"] = maximum
            edit["PreferredChars"] = preferred

        def _choice_group(self, kind, count, group, widget):
            count, group = signed(count), signed(group)
            if self._form is None:
                return
            if count < 0 or group < 0 or group == 2147483647:
                raise ValueError("invalid popup choice group")
            choice = dict(Count=count, Widget=widget, Rows={})


            self._choices[kind, group] = choice
            self._form["Content"].append(dict(Kind=kind, Group=group, Choice=choice))

        def _choice_text(self, kind, index, text, help, group):
            index, group, text, help = signed(index), signed(group), wide(text), wide(help)
            if self._form is None:
                return
            choice = self._choices.get((kind, group))
            if choice is not None and index < 0:
                raise IndexError("negative popup choice row")
            if choice is not None and index < choice["Count"]:
                choice["Rows"][index] = dict(Text=text, Help=help)

        def createCheckBoxes(self, count, group, /):
            self._choice_group("CheckBoxes", count, group, 35)

        def createPythonCheckBoxes(self, count, group, /):
            self._choice_group("CheckBoxes", count, group, 59)

        def createRadioButtons(self, count, group, /):
            self._choice_group("RadioButtons", count, group, 35)

        def createPythonRadioButtons(self, count, group, /):
            self._choice_group("RadioButtons", count, group, 59)

        def setCheckBoxText(self, index, text, group, /):
            self._choice_text("CheckBoxes", index, text, "", group)

        def setPythonCheckBoxText(self, index, text, help, group, /):
            self._choice_text("CheckBoxes", index, text, help, group)

        def setRadioButtonText(self, index, text, group, /):
            self._choice_text("RadioButtons", index, text, "", group)

        def setPythonRadioButtonText(self, index, text, help, group, /):
            self._choice_text("RadioButtons", index, text, help, group)

        def _list(self, help, group):
            help, group = wide(help), signed(group)
            if self._form is None:
                return
            self._choice_group("ListBox", 0, group, 0)
            self._form["Content"][-1]["Help"] = help
            self._choices["ListBox", group]["Selected"] = -1

        def createListBox(self, group, /):
            self._list("", group)

        def createListBoxXY(self, group, x, y, /):
            signed(x), signed(y)
            self._list("", group)

        def createPythonListBox(self, help, group, /):
            self._list(help, group)

        def createPythonListBoxXY(self, help, group, x, y, /):
            signed(x), signed(y)
            self._list(help, group)

        def addListBoxString(self, text, value, group, /):
            text, value, group = wide(text), signed(value), signed(group)
            if self._form is None:
                return
            choice = self._choices.get(("ListBox", group))
            if choice is not None:
                index = choice["Count"]
                choice["Rows"][index] = dict(Text=text, Data=value)
                choice["Count"] += 1
                if index == 0:
                    choice["Selected"] = 0

        def setSelectedListBoxString(self, value, group, /):
            value, group = signed(value), signed(group)
            if self._form is None:
                return
            choice = self._choices.get(("ListBox", group))
            if choice is not None:
                for index, row in choice["Rows"].items():
                    if row["Data"] == value:
                        choice["Selected"] = index
                        return

        def createPullDown(self, group, /):
            group = signed(group)
            if self._form is None:
                return
            content = self._form["Content"]
            if group < 0 or group >= 2147483647:
                raise ValueError("invalid PullDown group")
            pull = dict(Kind="PullDown", Group=group,
                        PullDown=dict(Items=[], Selected=-1))
            self._pulls[group] = pull
            content.append(pull)



        def createPullDownXY(self, group, x, y, /):
            signed(x), signed(y)
            self.createPullDown(signed(group))

        def createPythonPullDown(self, text, group, /):
            wide(text)
            self.createPullDown(signed(group))

        def createPythonPullDownXY(self, text, group, x, y, /):
            wide(text)
            self.createPullDownXY(group, x, y)

        def addPullDownString(self, text, value, group, /):
            text, value, group = wide(text), signed(value), signed(group)
            if self._form is None:
                return
            pull = self._pulls.get(group)
            if pull is None:
                return
            data = pull["PullDown"]
            data["Items"].append(dict(Text=text, Data=value))


            if len(data["Items"]) == 1:
                data["Selected"] = 0

        def setSelectedPulldownID(self, value, group, /):
            value, group = signed(value), signed(group)
            if self._form is None:
                return
            pull = self._pulls.get(group)
            if pull is None:
                return
            for ordinal, item in enumerate(pull["PullDown"]["Items"]):
                if item["Data"] == value:
                    pull["PullDown"]["Selected"] = ordinal
                    return

        def createSpinBox(self, index, help, default, increment, maximum, minimum):
            index, help = signed(index), wide(help)
            default, increment = signed(default), signed(increment)
            maximum, minimum = signed(maximum), signed(minimum)
            if self._form is None:
                return
            if index < 0 or index == 2147483647 or index in self._spins:
                raise ValueError("unsupported or duplicate SpinBox index")


            spin = dict(Kind="SpinBox", Help=help, Group=index,
                        Spin=dict(Value=default, Increment=increment,
                                  Maximum=maximum, Minimum=minimum))
            self._spins[index] = spin
            self._form["Content"].append(spin)

        def addPythonButtonXY(self, function, text, help, art, data1, data2, option, x, y, /):
            signed(x), signed(y)
            self.addPythonButton(function, text, help, art, data1, data2, option)

        def addPythonButton(self, function, text, help, art, data1, data2, option, /):
            function, art = narrow(function).decode("utf-8"), narrow(art).decode("utf-8")
            text, help = wide(text), wide(help)
            button_id, action_data = signed(data1), signed(data2)
            if not isinstance(option, int):
                raise TypeError("popup button option expects a boolean")
            if self._form is None:
                return
            buttons = self._form["Buttons"]
            index = len(buttons)


            if button_id == 2147483647:
                button_id = index
            buttons.append(dict(Text=text, Icon=art, Help=help, PythonFunction=function,
                                ID=button_id, Justify=4, Layout=1, Option=True,
                                Action=dict(Type=int(extensions.WidgetTypes.WIDGET_PYTHON),
                                            Data1=action_data, Data2=int(bool(option)))))
            self._form["Content"].append(dict(Kind="Button", Button=index))

        def addButtonXY(self, text, x, y, /):
            text = wide(text)
            signed(x), signed(y)
            if self._form is not None:
                self.addButton(text)

        def addButton(self, text, /):
            text = wide(text)
            form = self._form
            if form is None:
                return
            index = len(form["Buttons"])


            form["Buttons"].append(dict(Text=text, ID=index, Justify=4, Layout=1, Option=True,
                                        Action=dict(Type=int(extensions.WidgetTypes.WIDGET_GENERAL),
                                                    Data1=2147483647, Data2=2147483647)))
            form["Content"].append(dict(Kind="Button", Button=index))

        def launch(self, createOK=True, state=states.POPUPSTATE_IMMEDIATE):
            if self.isNone():
                return
            form = self._form
            if state not in (states.POPUPSTATE_IMMEDIATE, states.POPUPSTATE_MINIMIZED, states.POPUPSTATE_QUEUED):
                raise ValueError("invalid popup state")
            form["State"] = int(state)
            event, context, data = self._event, self._context, self._data
            form["NoEventContext"] = context == contexts.NO_EVENTCONTEXT
            def reply(result):
                if context != contexts.NO_EVENTCONTEXT:



                    received = marshal.loads(marshal.dumps(data, 1)) if data else None
                    player = extensions.CyGlobalContext().getGame().getActivePlayer()
                    sdk_module("CvEventInterface", True).applyEvent((event, player, received, result))


            submit(json.dumps(form, ensure_ascii=True), bool(createOK), reply)
            self._form = self._data = self._edits = self._spins = self._pulls = self._choices = None

    if "CyPopup" in vars(extensions):
        raise RuntimeError("SDK already provides event popups")
    CyPopup.__module__ = extensions.__name__
    extensions.CyPopup = CyPopup
