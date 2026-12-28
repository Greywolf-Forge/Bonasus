def bind_signs(extensions, send, count, at, read):
    class CySign:
        __slots__ = ('_sign_ref',)
        def __init__(self):
            raise TypeError("CySign is borrowed from CyEngine.getSignByIndex")
        def getPlot(self):
            row = read(self._sign_ref)
            return extensions.CyMap().plot(row[0], row[1])
        def getPlayerType(self):
            return read(self._sign_ref)[2]
        def getCaption(self):
            return _Unicode(read(self._sign_ref)[3].decode('utf-16-le', 'surrogatepass'))

    def get_sign(self, index):
        ref = at(index)
        sign = object.__new__(CySign)
        sign._sign_ref = ref
        return sign

    def add_sign(self, plot, player, caption):
        return send(0, plot, player, caption)

    def remove_sign(self, plot, player):
        return send(1, plot, player, None)

    def add_landmark(self, plot, caption):
        return send(2, plot, -1, caption)

    def remove_landmark(self, plot):
        return send(1, plot, -1, None)

    def landmark_popup(self, plot):
        return send(3, plot, -1, None)

    engine = extensions.CyEngine
    engine.addSign = add_sign
    engine.removeSign = remove_sign
    engine.addLandmark = add_landmark
    engine.removeLandmark = remove_landmark
    engine.addLandmarkPopup = landmark_popup
    engine.getNumSigns = lambda self: count()
    engine.getSignByIndex = get_sign
    extensions.CySign = CySign
