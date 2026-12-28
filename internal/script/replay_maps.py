def bind_replay_maps(extensions, game_generation, extract):
    from operator import index
    from weakref import WeakKeyDictionary




    borrowed = WeakKeyDictionary()
    current_halls = WeakKeyDictionary()
    game = extensions.CyGame
    hall = extensions.CyHallOfFameInfo
    game_get = game.getReplayInfo
    create = extensions.CyReplayInfo.createInfo
    hall_count = hall.getNumGames
    hall_get = hall.getReplayInfo
    hall_load = hall.loadReplays

    def game_replay(owner):
        generation = game_generation()
        record = game_get(owner)
        if record is not None:
            borrowed[record] = (1, owner, generation)
        return record

    def get_num(owner):
        game_generation()
        return hall_count(current_halls.get(owner,owner))

    def hall_replay(owner, ordinal):
        game_generation()
        ordinal = index(ordinal)
        owner = current_halls.get(owner,owner)
        if not 0 <= ordinal < hall_count(owner):
            raise IndexError("replay index outside the loaded Hall of Fame")
        record = hall_get(owner, ordinal)
        borrowed[record] = (2, owner, 0)
        return record

    def load_replays(owner):
        game_generation()
        former = current_halls.get(owner,owner)
        if not hall_count(former):
            return hall_load(former)



        fresh = hall()
        result = hall_load(fresh)
        current_halls[owner] = fresh
        return result

    def create_info(record, player):
        game_generation()
        if record in borrowed:
            raise ValueError("cannot replace an archived replay through a borrowed record")
        return create(record, player)

    def read(record):
        if not isinstance(record, extensions.CyReplayInfo):
            raise TypeError("setMinimapMap requires CyReplayInfo")
        live = game_generation()
        kind, owner, expected = borrowed.get(record, (0, None, 0))
        if kind == 1 and expected != live:
            raise ValueError("the game's replay has been replaced")
        return extract(record, kind)

    extensions.CyReplayInfo.createInfo = create_info
    game.getReplayInfo = game_replay
    hall.getNumGames = get_num
    hall.getReplayInfo = hall_replay
    hall.loadReplays = load_replays
    global replay_map
    replay_map = read
