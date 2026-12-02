# Plugin state fixture (38.4): the state is set once, when a new game's
# map is generated, and must survive the new game's reset.

STATE_VERSION = 1

EVENTS = ["map_generated"]

def on_event(ctx, event):
    if event.kind == "map_generated":
        ctx.set_state("seed %d %dx%d" % (event.seed, event.width, event.height))
