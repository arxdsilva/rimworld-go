# Plugin state fixture (38.4): version 2 whose migrate fails, so an older
# state is dropped and the count starts fresh.

STATE_VERSION = 2

def migrate(version, state):
    fail("counter cannot migrate version %d" % version)

def on_hour(ctx):
    s = ctx.state or {"count": 0}
    n = s["count"] + 1
    ctx.set_state({"count": n})
    if n % 3 == 1:
        ctx.message("counter %d" % n)
