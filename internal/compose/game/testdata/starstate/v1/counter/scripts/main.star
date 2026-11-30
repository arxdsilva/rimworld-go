# Plugin state fixture (38.4), version 1: the state is the int count of
# the hours this colony has seen; every third hour, from the first, it
# says the count.

STATE_VERSION = 1

def on_hour(ctx):
    n = (ctx.state or 0) + 1
    ctx.set_state(n)
    if n % 3 == 1:
        ctx.message("counter %d" % n)
